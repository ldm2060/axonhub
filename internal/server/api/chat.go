package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/gin-contrib/sse"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"

	"github.com/ldm2060/axonhub/internal/contexts"
	"github.com/ldm2060/axonhub/internal/log"
	"github.com/ldm2060/axonhub/internal/server/biz"
	"github.com/ldm2060/axonhub/internal/server/middleware"
	"github.com/ldm2060/axonhub/internal/server/orchestrator"
	"github.com/ldm2060/axonhub/internal/server/safeguards"
	"github.com/ldm2060/axonhub/llm"
	"github.com/ldm2060/axonhub/llm/httpclient"
	"github.com/ldm2060/axonhub/llm/streams"
	"github.com/ldm2060/axonhub/llm/transformer/openai/codex"
)

const (
	errTypeQuotaExhausted = "quota_exhausted"
	errCodeQuotaExhausted = "quota_exhausted"
)

// StreamWriter is a function type for writing stream events to the response.
type StreamWriter func(c *gin.Context, stream streams.Stream[*httpclient.StreamEvent], opts StreamWriteOptions)

type ChatCompletionProcessor interface {
	Process(ctx context.Context, genericReq *httpclient.Request) (orchestrator.ChatCompletionResult, error)
}

type HTTPStreamKeepaliveMode uint8

const (
	httpStreamKeepaliveDefault HTTPStreamKeepaliveMode = iota
	httpStreamKeepaliveSSE
	httpStreamKeepaliveJSONWhitespace
	httpStreamKeepaliveTextWhitespace
	httpStreamKeepaliveDisabled
)

// SSEKeepAliveConfig controls downstream heartbeats for SSE-compatible APIs.
type SSEKeepAliveConfig struct {
	Enabled  bool
	Interval time.Duration
}

type sseHeartbeatFormat uint8

const (
	sseHeartbeatNone sseHeartbeatFormat = iota
	sseHeartbeatOpenAI
	sseHeartbeatAnthropic
)

type ChatCompletionHandlers struct {
	ChatCompletionOrchestrator *orchestrator.ChatCompletionOrchestrator
	Processor                  ChatCompletionProcessor
	StreamWriter               StreamWriter
	RequestTimeout             time.Duration
	StreamIdleTimeout          time.Duration
	HTTPKeepaliveInterval      time.Duration
	HTTPKeepaliveMode          HTTPStreamKeepaliveMode
	sseKeepAlive               SSEKeepAliveConfig
	sseHeartbeatFormat         sseHeartbeatFormat
	streamAdapterFactory       streamAdapterFactory
	safeguardsConfig           safeguards.Config
	safeguardsConfigProvider   func(context.Context) (safeguards.Config, error)
	reviewer                   safeguards.ClassifierFunc
	inputUsageCache            *inputUsageCache
}

func NewChatCompletionHandlers(orchestrator *orchestrator.ChatCompletionOrchestrator) *ChatCompletionHandlers {
	return &ChatCompletionHandlers{
		ChatCompletionOrchestrator: orchestrator,
		Processor:                  orchestrator,
		StreamWriter:               WriteSSEStreamWithOptions,
		HTTPKeepaliveMode:          httpStreamKeepaliveSSE,
		inputUsageCache:            newInputUsageCache(),
	}
}

func (handlers *ChatCompletionHandlers) processor() ChatCompletionProcessor {
	if handlers.Processor != nil {
		return handlers.Processor
	}

	return handlers.ChatCompletionOrchestrator
}

func (handlers *ChatCompletionHandlers) systemService() *biz.SystemService {
	if handlers.ChatCompletionOrchestrator == nil {
		return nil
	}

	return handlers.ChatCompletionOrchestrator.SystemService
}

func keepaliveModeForWriter(writer StreamWriter) HTTPStreamKeepaliveMode {
	if writer == nil {
		return httpStreamKeepaliveSSE
	}

	pointer := reflect.ValueOf(writer).Pointer()
	switch pointer {
	case reflect.ValueOf(WriteSSEStreamWithOptions).Pointer():
		return httpStreamKeepaliveSSE
	case reflect.ValueOf(WriteGeminiStreamWithOptions).Pointer():
		return httpStreamKeepaliveJSONWhitespace
	case reflect.ValueOf(WriteJSONStreamWithOptions).Pointer():
		return httpStreamKeepaliveTextWhitespace
	case reflect.ValueOf(WriteBinaryStreamWithOptions).Pointer():
		return httpStreamKeepaliveDisabled
	default:
		return httpStreamKeepaliveDisabled
	}
}

// WithStreamWriter returns a new ChatCompletionHandlers with the specified stream writer.
func (handlers *ChatCompletionHandlers) WithStreamWriter(writer StreamWriter) *ChatCompletionHandlers {
	copy := *handlers
	copy.StreamWriter = writer
	// Recompute for the new writer instead of carrying a stale mode from the
	// previous one; effectiveHTTPKeepaliveMode only falls back when unset.
	copy.HTTPKeepaliveMode = keepaliveModeForWriter(writer)
	return &copy
}

func (handlers *ChatCompletionHandlers) ChatCompletion(c *gin.Context) {
	ctx := c.Request.Context()

	// Use ReadHTTPRequest to parse the request
	genericReq, err := httpclient.ReadHTTPRequest(c.Request)
	if err != nil {
		httpErr := handlers.ChatCompletionOrchestrator.Inbound.TransformError(ctx, err)
		c.JSON(httpErr.StatusCode, json.RawMessage(httpErr.Body))

		return
	}

	handlers.ChatCompletionWithRequest(c, genericReq)
}

func requestBodyWantsStream(genericReq *httpclient.Request) bool {
	if genericReq == nil {
		return false
	}

	if strings.Contains(strings.ToLower(genericReq.Path), ":streamgeneratecontent") {
		return true
	}

	if len(genericReq.Body) == 0 {
		return false
	}

	if gjson.GetBytes(genericReq.Body, "stream").Bool() {
		return true
	}

	return strings.TrimSpace(gjson.GetBytes(genericReq.Body, "stream_format").String()) != ""
}

type processResult struct {
	result orchestrator.ChatCompletionResult
	err    error
}

func (handlers *ChatCompletionHandlers) effectiveHTTPKeepaliveMode() HTTPStreamKeepaliveMode {
	if handlers.HTTPKeepaliveMode != httpStreamKeepaliveDefault {
		return handlers.HTTPKeepaliveMode
	}

	return keepaliveModeForWriter(handlers.StreamWriter)
}

func keepalivePayload(mode HTTPStreamKeepaliveMode) ([]byte, string) {
	switch mode {
	case httpStreamKeepaliveSSE:
		return []byte(": keepalive\n\n"), sse.ContentType
	case httpStreamKeepaliveJSONWhitespace:
		return []byte("[\n"), "application/json; charset=UTF-8"
	case httpStreamKeepaliveTextWhitespace:
		return []byte("\n"), "text/plain; charset=utf-8"
	default:
		return nil, ""
	}
}

func (handlers *ChatCompletionHandlers) configuredHTTPKeepaliveInterval(ctx context.Context) time.Duration {
	if handlers.HTTPKeepaliveInterval > 0 {
		return handlers.HTTPKeepaliveInterval
	}

	svc := handlers.systemService()
	if svc == nil {
		return 0
	}
	settings, err := svc.StreamingSettingsForRuntime(ctx)
	if err != nil || settings == nil || settings.HTTPStreamKeepaliveIntervalSeconds <= 0 {
		return 0
	}

	return time.Duration(settings.HTTPStreamKeepaliveIntervalSeconds) * time.Second
}

func processWithHTTPKeepalive(
	c *gin.Context,
	ctx context.Context,
	processor ChatCompletionProcessor,
	genericReq *httpclient.Request,
	opts StreamWriteOptions,
	mode HTTPStreamKeepaliveMode,
	payload []byte,
	contentType string,
) (orchestrator.ChatCompletionResult, error) {
	resultCh := make(chan processResult)
	abandoned := make(chan struct{})
	defer close(abandoned)
	deliver := func(processed processResult) {
		select {
		case resultCh <- processed:
		case <-abandoned:
			// Process can finish after cancellation or a failed keepalive write.
			// Nobody will consume its stream then, so release upstream resources.
			if processed.result.ChatCompletionStream != nil {
				_ = processed.result.ChatCompletionStream.Close()
			}
		}
	}
	go func() {
		defer func() {
			if cause := recover(); cause != nil {
				log.Warn(ctx, "Chat completion process panic recovered", log.Any("panic", cause))
				deliver(processResult{err: fmt.Errorf("chat completion process panic: %v", cause)})
			}
		}()

		result, err := processor.Process(ctx, genericReq)
		deliver(processResult{result: result, err: err})
	}()

	var keepalive <-chan time.Time
	if opts.KeepaliveInterval > 0 {
		ticker := time.NewTicker(opts.KeepaliveInterval)
		defer ticker.Stop()
		keepalive = ticker.C
	}
	var idle <-chan time.Time
	if opts.IdleTimeout > 0 {
		timer := time.NewTimer(opts.IdleTimeout)
		defer timer.Stop()
		idle = timer.C
	}
	wroteKeepalive := false

	for {
		select {
		case <-ctx.Done():
			return orchestrator.ChatCompletionResult{}, ctx.Err()
		case <-idle:
			if opts.Cancel != nil {
				opts.Cancel()
			}
			return orchestrator.ChatCompletionResult{}, fmt.Errorf("%w waiting for first response after %s", ErrStreamIdleTimeout, opts.IdleTimeout)
		case processed := <-resultCh:
			return processed.result, processed.err
		case <-keepalive:
			if contentType != "" {
				c.Header("Content-Type", contentType)
			}
			c.Header("Cache-Control", "no-cache, no-transform")
			c.Header("Connection", "keep-alive")
			c.Header("X-Accel-Buffering", "no")
			if mode == httpStreamKeepaliveJSONWhitespace && wroteKeepalive {
				payload = []byte("\n")
			}
			if err := writeStreamChunk(ctx, c.Writer, payload); err != nil {
				return orchestrator.ChatCompletionResult{}, err
			}
			wroteKeepalive = true
		}
	}
}

func (handlers *ChatCompletionHandlers) writeCommittedProcessError(c *gin.Context, ctx context.Context, err error, mode HTTPStreamKeepaliveMode) {
	switch mode {
	case httpStreamKeepaliveSSE:
		c.SSEvent("error", FormatStreamError(ctx, err))
		c.Writer.Flush()
	case httpStreamKeepaliveJSONWhitespace:
		body, marshalErr := json.Marshal(FormatStreamError(ctx, err))
		if marshalErr != nil {
			log.Warn(ctx, "Failed to marshal committed stream error", log.Cause(marshalErr))
			return
		}
		if _, writeErr := c.Writer.Write(body); writeErr != nil {
			log.Warn(ctx, "Failed to write committed stream error", log.Cause(writeErr))
			return
		}
		if _, writeErr := c.Writer.Write([]byte("]")); writeErr != nil {
			log.Warn(ctx, "Failed to close committed Gemini stream", log.Cause(writeErr))
			return
		}
		c.Writer.Flush()
	case httpStreamKeepaliveTextWhitespace:
		if _, writeErr := c.Writer.Write([]byte("3:" + strconv.Quote(err.Error()) + "\n")); writeErr != nil {
			log.Warn(ctx, "Failed to write committed stream error", log.Cause(writeErr))
			return
		}
		c.Writer.Flush()
	}
}

func (handlers *ChatCompletionHandlers) ChatCompletionWithRequest(c *gin.Context, genericReq *httpclient.Request) {
	if genericReq != nil {
		// Narrow the total LLM budget now that the response mode is known, then
		// keep the handler-lifetime cancellation so a dying downstream write
		// tears down the upstream stream too.
		cancelTimeout := middleware.SelectLLMTimeout(c, requestStreams(genericReq))
		defer cancelTimeout()
	}

	ctx, cancelStream := context.WithCancel(c.Request.Context())
	defer cancelStream()
	c.Request = c.Request.WithContext(ctx)
	if genericReq != nil && genericReq.RawRequest != nil {
		genericReq.RawRequest = genericReq.RawRequest.WithContext(c.Request.Context())
	}
	started := time.Now()

	if genericReq == nil || len(genericReq.Body) == 0 {
		JSONError(c, http.StatusBadRequest, errors.New("Request body is empty"))
		return
	}

	config := handlers.safeguardsConfig
	// Only Claude Code requests asking for server-side safeguards need the settings lookup.
	if handlers.safeguardsConfigProvider != nil && gjson.GetBytes(genericReq.Body, "safeguards.#(type==\"dangerous_tool_use\")").Exists() {
		var err error
		config, err = handlers.safeguardsConfigProvider(ctx)
		if err != nil {
			log.Error(ctx, "Unable to load Claude Code safeguards settings", log.Cause(err))
			JSONError(c, http.StatusInternalServerError, errors.New("Unable to load Claude Code safeguards settings"))
			return
		}
	}
	evaluator, prepared, err := prepareSafeguardsRequest(genericReq, config, handlers.reviewer)
	if err != nil {
		JSONError(c, http.StatusBadRequest, err)
		return
	}
	genericReq = prepared

	streaming := requestBodyWantsStream(genericReq)
	if !streaming && handlers.RequestTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, handlers.RequestTimeout)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
	}

	// The safeguards reviewer may share a channel with the main request; a
	// separate cancel lets wrapSafeguardsStream free the upstream slot early.
	processCtx := ctx
	var abortUpstream context.CancelFunc
	if evaluator != nil {
		ctx = orchestrator.WithSafeguardsParent(ctx)
		processCtx, abortUpstream = context.WithCancel(ctx)
		defer abortUpstream()
	}

	// log.Debug(ctx, "Chat completion request", log.Any("request", genericReq))

	keepaliveMode := handlers.effectiveHTTPKeepaliveMode()
	keepalivePayload, keepaliveContentType := keepalivePayload(keepaliveMode)
	keepaliveInterval := time.Duration(0)
	responseCommittedByKeepalive := false
	if streaming && len(keepalivePayload) > 0 {
		keepaliveInterval = handlers.configuredHTTPKeepaliveInterval(ctx)
	}

	var (
		result     orchestrator.ChatCompletionResult
		processErr error
	)
	if keepaliveInterval > 0 || (streaming && handlers.StreamIdleTimeout > 0) {
		result, processErr = processWithHTTPKeepalive(
			c,
			processCtx,
			handlers.processor(),
			genericReq,
			StreamWriteOptions{KeepaliveInterval: keepaliveInterval, IdleTimeout: handlers.StreamIdleTimeout, Cancel: cancelStream},
			keepaliveMode,
			keepalivePayload,
			keepaliveContentType,
		)
		responseCommittedByKeepalive = c.Writer.Written()
	} else {
		result, processErr = handlers.processor().Process(processCtx, genericReq)
	}
	if processErr != nil {
		log.Error(ctx, "Error processing chat completion", log.Cause(processErr))
		if c.Writer.Written() {
			handlers.writeCommittedProcessError(c, ctx, processErr, keepaliveMode)
			return
		}

		httpErr := transformOrchestratorError(ctx, processErr, handlers.ChatCompletionOrchestrator)
		c.JSON(httpErr.StatusCode, json.RawMessage(httpErr.Body))

		return
	}

	writeForwardResponseHeaders(c, genericReq, result)

	if result.ChatCompletion != nil {
		resp := result.ChatCompletion
		copyCodexTurnStateHeader(c.Writer.Header(), resp.Headers)

		contentType := "application/json"
		if ct := resp.Headers.Get("Content-Type"); ct != "" {
			contentType = ct
		}

		body, err := evaluator.AnnotateResponse(ctx, resp.Body)
		if err != nil {
			JSONError(c, http.StatusBadGateway, err)
			return
		}
		c.Data(resp.StatusCode, contentType, body)

		return
	}

	if result.ChatCompletionStream != nil {
		defer func() {
			log.Debug(ctx, "Close chat stream")

			err := result.ChatCompletionStream.Close()
			if waiter, ok := result.ChatCompletionStream.(streams.FinalizationWaiter); ok {
				waiter.WaitForFinalization()
			}
			if err != nil {
				logger.Error(ctx, "Error closing stream", log.Cause(err))
			}
		}()

		c.Header("Access-Control-Allow-Origin", "*")

		source := wrapAnthropicInputUsage(result.ChatCompletionStream, genericReq, newInputUsageCalibration(ctx, handlers.inputUsageCache, result.Route, started))
		source = wrapSafeguardsStream(ctx, source, evaluator, abortUpstream, result.ReleaseChannelAdmission)
		stream := newUpstreamErrorStream(ctx, source, handlers.systemService())

		if genericReq != nil && strings.HasSuffix(genericReq.Path, "/responses") {
			stream = primeCodexTurnStateHeader(c.Writer.Header(), stream)
		}

		// Upstream's Decisions/responses endpoints register a stream adapter that
		// rewrites events and encodes protocol-shaped error events; apply it before
		// handing the stream to the writer so the encoder rides along in opts.
		var encodeErr StreamErrorEncoder
		if handlers.streamAdapterFactory != nil {
			stream, encodeErr = handlers.streamAdapterFactory(ctx, stream, handlers.systemService())
		}

		// When per-API SSE keep-alive is enabled, use the heartbeat-aware SSE
		// writer (upstream 2d7d7c86). Otherwise use the configured stream writer
		// with our existing StreamWriteOptions flow.
		opts := StreamWriteOptions{
			IdleTimeout:              handlers.StreamIdleTimeout,
			KeepaliveInterval:        keepaliveInterval,
			ResponseAlreadyCommitted: responseCommittedByKeepalive,
			Cancel:                   cancelStream,
			ErrorEncoder:             encodeErr,
		}
		if handlers.sseKeepAlive.Enabled && handlers.sseKeepAlive.Interval > 0 && handlers.sseHeartbeatFormat != sseHeartbeatNone {
			opts.KeepaliveInterval = handlers.sseKeepAlive.Interval
			opts.heartbeatFormat = handlers.sseHeartbeatFormat
			WriteSSEStreamWithOptions(c, stream, opts)
			return
		}

		streamWriter := handlers.StreamWriter
		if streamWriter == nil {
			streamWriter = WriteSSEStreamWithOptions
		}

		streamWriter(c, stream, opts)
	}
}

func writeForwardResponseHeaders(c *gin.Context, request *httpclient.Request, result orchestrator.ChatCompletionResult) {
	if !result.CodexResponseHeadersSupported || request == nil || !strings.HasSuffix(request.Path, "/responses") || codex.GetSessionIDFromHeaders(request.Headers) == "" {
		return
	}

	var headers http.Header
	if result.ChatCompletion != nil {
		headers = result.ChatCompletion.Headers
	} else {
		headers = httpclient.GetResponseHeaders(result.ChatCompletionStream)
	}

	_ = httpclient.MergeForwardResponseHeaders(c.Writer.Header(), headers)
}

func copyCodexTurnStateHeader(dst, src http.Header) {
	if dst == nil || src == nil {
		return
	}

	if value := src.Get(codex.TurnStateHeader); value != "" {
		dst.Set(codex.TurnStateHeader, value)
	}
}

// primedStream keeps the first upstream event available after response headers
// have been copied to the downstream writer. HTTP stream executors expose
// transport headers on that first event, and SSE headers must be sent before
// the first flush.
type primedStream struct {
	stream  streams.Stream[*httpclient.StreamEvent]
	first   *httpclient.StreamEvent
	pending bool
}

func primeCodexTurnStateHeader(dst http.Header, stream streams.Stream[*httpclient.StreamEvent]) streams.Stream[*httpclient.StreamEvent] {
	if stream == nil || !stream.Next() {
		return stream
	}

	first := stream.Current()
	if first != nil {
		copyCodexTurnStateHeader(dst, first.Headers)
	}

	return &primedStream{stream: stream, first: first, pending: true}
}

func (s *primedStream) Next() bool {
	if s.pending {
		return true
	}

	return s.stream.Next()
}

func (s *primedStream) Current() *httpclient.StreamEvent {
	if s.pending {
		s.pending = false
		return s.first
	}

	return s.stream.Current()
}

func (s *primedStream) Err() error {
	return s.stream.Err()
}

func (s *primedStream) ExpectedStreamChoices() int {
	return streamExpectedChoices(s.stream)
}

func (s *primedStream) Close() error {
	return s.stream.Close()
}

// StreamErrorFormatter formats a stream error into a JSON-serializable object for SSE error events.
type StreamErrorFormatter func(ctx context.Context, err error) any

// maxStreamEventsAfterCancel bounds how many events the stream writers drain after
// the request context is canceled. Draining lets persistence wrappers observe a
// buffered terminal event, but streams are expected to end promptly on cancellation;
// the cap only guards against implementations that ignore it.
const maxStreamEventsAfterCancel = 256

const sseWriteTimeout = 30 * time.Second

// WriteSSEStream writes stream events as Server-Sent Events (SSE) with default error formatting.
func WriteSSEStream(c *gin.Context, stream streams.Stream[*httpclient.StreamEvent]) {
	WriteSSEStreamWithOptionsAndErrorFormatter(c, stream, StreamWriteOptions{}, FormatStreamError)
}

func WriteSSEStreamWithOptions(c *gin.Context, stream streams.Stream[*httpclient.StreamEvent], opts StreamWriteOptions) {
	WriteSSEStreamWithOptionsAndErrorFormatter(c, stream, opts, FormatStreamError)
}

// WriteSSEStreamWithErrorFormatter writes stream events as SSE with a custom error formatter.
func WriteSSEStreamWithErrorFormatter(c *gin.Context, stream streams.Stream[*httpclient.StreamEvent], formatErr StreamErrorFormatter) {
	WriteSSEStreamWithOptionsAndErrorFormatter(c, stream, StreamWriteOptions{}, formatErr)
}

func WriteSSEStreamWithOptionsAndErrorFormatter(c *gin.Context, stream streams.Stream[*httpclient.StreamEvent], opts StreamWriteOptions, formatErr StreamErrorFormatter) {
	encodeErr := encodeStreamError(formatErr)
	if opts.ErrorEncoder != nil {
		encodeErr = opts.ErrorEncoder
	}
	writeSSEStreamWithoutHeartbeat(c, stream, opts, encodeErr)
}

// writeSSEStream dispatches between the heartbeat-aware SSE writer and the
// default writer based on the keep-alive configuration.
func writeSSEStream(
	c *gin.Context,
	stream streams.Stream[*httpclient.StreamEvent],
	formatErr StreamErrorFormatter,
	keepAlive SSEKeepAliveConfig,
	heartbeatFormat sseHeartbeatFormat,
) {
	writeEncodedSSEStream(c, stream, encodeStreamError(formatErr), keepAlive, heartbeatFormat)
}

// writeEncodedSSEStream is the encoder-flavored dispatcher. Our writer loop
// handles heartbeats through StreamWriteOptions, so the keep-alive config is
// mapped onto opts and both shapes funnel into writeSSEStreamWithoutHeartbeat.
func writeEncodedSSEStream(
	c *gin.Context,
	stream streams.Stream[*httpclient.StreamEvent],
	encodeErr StreamErrorEncoder,
	keepAlive SSEKeepAliveConfig,
	heartbeatFormat sseHeartbeatFormat,
) {
	opts := StreamWriteOptions{ErrorEncoder: encodeErr}
	if keepAlive.Enabled && keepAlive.Interval > 0 && heartbeatFormat != sseHeartbeatNone {
		opts.KeepaliveInterval = keepAlive.Interval
		opts.heartbeatFormat = heartbeatFormat
	}
	writeSSEStreamWithoutHeartbeat(c, stream, opts, encodeErr)
}

func writeSSEStreamWithoutHeartbeat(c *gin.Context, stream streams.Stream[*httpclient.StreamEvent], opts StreamWriteOptions, encodeErr StreamErrorEncoder) {
	ctx := c.Request.Context()
	clientDisconnected := false

	defer func() {
		clearSSEWriteDeadline(ctx, c.Writer)
		if clientDisconnected {
			log.Warn(ctx, "Client disconnected")
		}
	}()

	// Set SSE headers
	setSSEHeaders(c)
	if err := flushSSE(ctx, c.Writer); err != nil {
		clientDisconnected = true
		log.Warn(ctx, "Failed to flush SSE headers", log.Cause(err))

		return
	}

	waiter := newStreamEventWaiter(ctx, stream, opts)
	defer waiter.Stop()
	eventsAfterCancel := 0
	terminalSeen := false
	terminalTracker := orchestrator.NewStreamTerminalTracker(streamExpectedChoices(stream))
	for {
		result := waiter.Next()
		if result.heartbeat {
			var err error
			if opts.heartbeatFormat != sseHeartbeatNone {
				err = writeSSEHeartbeatEvent(ctx, c.Writer, opts.heartbeatFormat)
			} else {
				err = writeAndFlushSSE(ctx, c.Writer, func(writer io.Writer) error {
					_, writeErr := writer.Write([]byte(": keepalive\n\n"))
					return writeErr
				})
			}
			if err != nil {
				clientDisconnected = true
				log.Warn(ctx, "Failed to write SSE keepalive", log.Cause(err))
				return
			}
			continue
		}
		if result.ok {
			cur := result.event
			if ctx.Err() != nil {
				eventsAfterCancel++
				if eventsAfterCancel > maxStreamEventsAfterCancel {
					log.Warn(ctx, "Stream still producing after cancellation, aborting drain",
						log.Int("events_after_cancel", eventsAfterCancel))
					writeSSEStreamEnd(c, ctx, ctx.Err(), encodeErr, terminalSeen, &clientDisconnected)

					return
				}
			}
			if err := writeStreamDelivery(ctx, stream, func() (bool, error) {
				if err := writeSSEEvent(ctx, c.Writer, cur.Type, cur.Data); err != nil {
					return false, err
				}
				terminal := !terminalSeen && terminalTracker.Observe(cur)
				if terminal {
					terminalSeen = true
				}
				return terminal, nil
			}); err != nil {
				clientDisconnected = true
				log.Warn(ctx, "Failed to write SSE event", log.Cause(err))

				return
			}
			log.Debug(ctx, "write stream event", log.Any("event", cur))
			continue
		}

		if result.err != nil && (errors.Is(result.err, context.Canceled) || errors.Is(result.err, context.DeadlineExceeded)) {
			// The waiter surfaced the request context's cancellation before the
			// stream's own error. Drain remaining buffered events so the request
			// is marked completed rather than canceled when the client disconnects
			// right after the terminal event, then let writeSSEStreamEnd decide
			// whether the stream's own error or the context deadline is reported.
			if buffered := waiter.DrainBuffered(); buffered.ok {
				eventsAfterCancel++
				if eventsAfterCancel > maxStreamEventsAfterCancel {
					log.Warn(ctx, "Stream still producing after cancellation, aborting drain",
						log.Int("events_after_cancel", eventsAfterCancel))
					writeSSEStreamEnd(c, ctx, ctx.Err(), encodeErr, terminalSeen, &clientDisconnected)

					return
				}
				if terminalTracker.Observe(buffered.event) {
					terminalSeen = true
				}
				if err := writeSSEEvent(ctx, c.Writer, buffered.event.Type, buffered.event.Data); err != nil {
					clientDisconnected = true
					log.Warn(ctx, "Failed to write SSE event", log.Cause(err))

					return
				}
			}
			for stream.Next() {
				eventsAfterCancel++
				if eventsAfterCancel > maxStreamEventsAfterCancel {
					log.Warn(ctx, "Stream still producing after cancellation, aborting drain",
						log.Int("events_after_cancel", eventsAfterCancel))
					writeSSEStreamEnd(c, ctx, ctx.Err(), encodeErr, terminalSeen, &clientDisconnected)

					return
				}
				cur := stream.Current()
				if terminalTracker.Observe(cur) {
					terminalSeen = true
				}
				if err := writeSSEEvent(ctx, c.Writer, cur.Type, cur.Data); err != nil {
					clientDisconnected = true
					log.Warn(ctx, "Failed to write SSE event", log.Cause(err))

					return
				}
			}
			writeSSEStreamEnd(c, ctx, stream.Err(), encodeErr, terminalSeen, &clientDisconnected)

			return
		}

		if result.err != nil && errors.Is(result.err, ErrStreamIdleTimeout) {
			log.Warn(ctx, "Stream idle timeout, stopping stream", log.Duration("idle_timeout", opts.IdleTimeout), log.Cause(result.err))
		}

		writeSSEStreamEnd(c, ctx, result.err, encodeErr, terminalSeen, &clientDisconnected)

		return
	}
}

func streamExpectedChoices(stream streams.Stream[*httpclient.StreamEvent]) int {
	if s, ok := stream.(interface{ ExpectedStreamChoices() int }); ok {
		return s.ExpectedStreamChoices()
	}
	return 0
}

func writeSSEStreamWithHeartbeat(
	c *gin.Context,
	stream streams.Stream[*httpclient.StreamEvent],
	formatErr StreamErrorFormatter,
	interval time.Duration,
	heartbeatFormat sseHeartbeatFormat,
) {
	WriteSSEStreamWithOptionsAndErrorFormatter(c, stream, StreamWriteOptions{
		KeepaliveInterval: interval,
		heartbeatFormat:   heartbeatFormat,
	}, formatErr)
}

func writeSSEStreamEnd(
	c *gin.Context,
	ctx context.Context,
	streamErr error,
	encodeErr StreamErrorEncoder,
	terminalSeen bool,
	clientDisconnected *bool,
) {
	switch {
	case errors.Is(streamErr, ErrStreamIdleTimeout) && !terminalSeen:
		if err := writeSSEErrorEvent(ctx, c.Writer, encodeErr, streamErr); err != nil {
			*clientDisconnected = true
			log.Warn(ctx, "Failed to write SSE idle timeout error", log.Cause(err))
		}
	case terminalSeen:
		if streamErr != nil && !errors.Is(streamErr, context.Canceled) {
			log.Warn(ctx, "Stream error after terminal event was delivered, suppressing trailing error event", log.Cause(streamErr))
		}
	case errors.Is(ctx.Err(), context.DeadlineExceeded) &&
		(streamErr == nil || errors.Is(streamErr, context.Canceled) || errors.Is(streamErr, context.DeadlineExceeded)):
		streamErr = ctx.Err()
		log.Error(ctx, "Stream deadline exceeded", log.Cause(streamErr))
		if err := writeSSEErrorEvent(ctx, c.Writer, encodeErr, streamErr); err != nil {
			*clientDisconnected = true
			log.Warn(ctx, "Failed to write SSE deadline error", log.Cause(err))
		}
	case streamErr != nil:
		if errors.Is(streamErr, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
			*clientDisconnected = true

			if !errors.Is(streamErr, context.Canceled) {
				log.Warn(ctx, "Stream error after client disconnected", log.Cause(streamErr))
			}
		} else {
			log.Error(ctx, "Error in stream", log.Cause(streamErr))
			if err := writeSSEErrorEvent(ctx, c.Writer, encodeErr, streamErr); err != nil {
				*clientDisconnected = true
				log.Warn(ctx, "Failed to write SSE stream error", log.Cause(err))
			}
		}
	case errors.Is(ctx.Err(), context.Canceled):
		*clientDisconnected = true
	case !terminalSeen:
		log.Error(ctx, "Stream ended without terminal event, reporting incomplete stream to client",
			log.Cause(orchestrator.ErrStreamIncomplete))
		if err := writeSSEErrorEvent(ctx, c.Writer, encodeErr, orchestrator.ErrStreamIncomplete); err != nil {
			*clientDisconnected = true
			log.Warn(ctx, "Failed to write incomplete SSE stream error", log.Cause(err))
		}
	}
}

func writeSSEErrorEvent(ctx context.Context, writer http.ResponseWriter, encodeErr StreamErrorEncoder, err error) error {
	event, encodeError := encodeErr(ctx, orchestrator.ClassifyUpstreamTransportError(err))
	if encodeError != nil {
		return encodeError
	}
	return writeSSEEvent(ctx, writer, event.Type, event.Data)
}

func writeSSEEvent(ctx context.Context, writer http.ResponseWriter, event string, data any) error {
	return writeAndFlushSSE(ctx, writer, func(writer io.Writer) error {
		errorWriter := &sseErrorWriter{writer: writer, err: nil}
		if err := sse.Encode(errorWriter, sse.Event{Id: "", Retry: 0, Event: event, Data: data}); err != nil {
			return err
		}

		return errorWriter.err
	})
}

type sseErrorWriter struct {
	writer io.Writer
	err    error
}

func (w *sseErrorWriter) Write(data []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}

	n, err := w.writer.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		w.err = err
	}

	return n, err
}

func (w *sseErrorWriter) WriteString(data string) (int, error) {
	if w.err != nil {
		return 0, w.err
	}

	n, err := io.WriteString(w.writer, data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		w.err = err
	}

	return n, err
}

func writeSSEHeartbeatEvent(ctx context.Context, writer http.ResponseWriter, format sseHeartbeatFormat) error {
	return writeAndFlushSSE(ctx, writer, func(writer io.Writer) error {
		return writeSSEHeartbeat(writer, format)
	})
}

func flushSSE(ctx context.Context, writer http.ResponseWriter) error {
	return writeAndFlushSSE(ctx, writer, nil)
}

// JSON, text and binary streams need the same bounded writes as SSE; a slow
// downstream must not hold a user slot indefinitely after upstream activity.
func writeStreamChunk(ctx context.Context, writer http.ResponseWriter, chunks ...[]byte) error {
	return writeAndFlushSSE(ctx, writer, func(writer io.Writer) error {
		for _, chunk := range chunks {
			if _, err := writer.Write(chunk); err != nil {
				return err
			}
		}
		return nil
	})
}

func writeAndFlushSSE(ctx context.Context, writer http.ResponseWriter, write func(io.Writer) error) error {
	refreshSSEWriteDeadline(ctx, writer)
	defer clearSSEWriteDeadline(ctx, writer)

	if write != nil {
		errorWriter := &sseErrorWriter{writer: writer}
		if err := write(errorWriter); err != nil {
			return err
		}
		if errorWriter.err != nil {
			return errorWriter.err
		}
	}

	return flushResponseWriter(writer)
}

type responseWriterFlushError interface {
	FlushError() error
}

type responseWriterUnwrapper interface {
	Unwrap() http.ResponseWriter
}

func flushResponseWriter(writer http.ResponseWriter) error {
	if headerWriter, ok := writer.(interface{ WriteHeaderNow() }); ok {
		headerWriter.WriteHeaderNow()
	}
	if flusher, ok := writer.(responseWriterFlushError); ok {
		return flusher.FlushError()
	}
	if unwrapper, ok := writer.(responseWriterUnwrapper); ok {
		return flushResponseWriter(unwrapper.Unwrap())
	}
	if flusher, ok := writer.(http.Flusher); ok {
		flusher.Flush()

		return nil
	}

	return http.ErrNotSupported
}

func refreshSSEWriteDeadline(ctx context.Context, writer http.ResponseWriter) {
	setSSEWriteDeadline(ctx, writer, time.Now().Add(sseWriteTimeout))
}

func clearSSEWriteDeadline(ctx context.Context, writer http.ResponseWriter) {
	setSSEWriteDeadline(ctx, writer, time.Time{})
}

func setSSEWriteDeadline(ctx context.Context, writer http.ResponseWriter, deadline time.Time) {
	err := http.NewResponseController(writer).SetWriteDeadline(deadline)
	if err != nil && !errors.Is(err, http.ErrNotSupported) {
		log.Warn(ctx, "Failed to set SSE write deadline", log.Cause(err))
	}
}

func setSSEHeaders(c *gin.Context) {
	setSSEResponseHeaders(c.Writer.Header())
}

func setSSEResponseHeaders(header http.Header) {
	header.Set("Content-Type", sse.ContentType)
	header.Set("Cache-Control", "no-cache, no-transform")
	header.Set("Connection", "keep-alive")
	header.Set("X-Accel-Buffering", "no")
}

func writeSSEHeartbeat(writer io.Writer, format sseHeartbeatFormat) error {
	switch format {
	case sseHeartbeatOpenAI:
		_, err := io.WriteString(writer, ": keep-alive\n\n")
		return err
	case sseHeartbeatAnthropic:
		_, err := io.WriteString(writer, "event: ping\ndata: {\"type\":\"ping\"}\n\n")
		return err
	default:
		return errors.New("unsupported SSE heartbeat format")
	}
}

// WriteBinaryStream writes raw bytes from stream events directly to the response body.
// The first chunk type is treated as the stream Content-Type when present.
func WriteBinaryStream(c *gin.Context, stream streams.Stream[*httpclient.StreamEvent]) {
	WriteBinaryStreamWithOptions(c, stream, StreamWriteOptions{})
}

func WriteBinaryStreamWithOptions(c *gin.Context, stream streams.Stream[*httpclient.StreamEvent], opts StreamWriteOptions) {
	ctx := c.Request.Context()
	clientDisconnected := false
	headersWritten := false
	contentType := "application/octet-stream"

	defer func() {
		if clientDisconnected {
			log.Warn(ctx, "Client disconnected")
		}
	}()

	waiter := newStreamEventWaiter(ctx, stream, opts)
	defer waiter.Stop()
	terminalDelivered := false
	for {
		result := waiter.Next()
		if !result.ok {
			if result.err != nil {
				if errors.Is(result.err, context.Canceled) || errors.Is(result.err, context.DeadlineExceeded) {
					// Drain remaining buffered events so the request is marked
					// completed rather than canceled when the client disconnects
					// right after the terminal event.
					eventsAfterCancel := 0
					for stream.Next() {
						eventsAfterCancel++
						if eventsAfterCancel > maxStreamEventsAfterCancel {
							clientDisconnected = true
							log.Warn(ctx, "Binary stream still producing after cancellation, aborting drain",
								log.Int("events_after_cancel", eventsAfterCancel))
							return
						}
					}
					if err := stream.Err(); err != nil && !errors.Is(err, context.Canceled) {
						log.Warn(ctx, "Binary stream error after client disconnected", log.Cause(err))
					}
					clientDisconnected = true
					log.Warn(ctx, "Context done, stopping binary stream", log.Cause(result.err))
					return
				}

				if errors.Is(result.err, ErrStreamIdleTimeout) {
					log.Warn(ctx, "Stream idle timeout, stopping binary stream", log.Duration("idle_timeout", opts.IdleTimeout), log.Cause(result.err))
				} else {
					log.Error(ctx, "Error in binary stream", log.Cause(result.err))
				}

				if !headersWritten {
					failure := orchestrator.ClassifyUpstreamTransportError(result.err)
					c.JSON(streamErrorStatus(failure), FormatStreamError(ctx, failure))
					return
				}
			}

			if err := writeStreamDelivery(ctx, stream, func() (bool, error) {
				return terminalDelivered, flushResponseWriter(c.Writer)
			}); err != nil {
				clientDisconnected = true
				log.Warn(ctx, "Failed to flush binary stream", log.Cause(err))
			}

			return
		}

		cur := result.event
		if cur != nil && cur.Type == httpclient.BinaryStreamDoneEventType {
			terminalDelivered = true
			continue
		}

		if cur == nil || len(cur.Data) == 0 {
			continue
		}

		if !headersWritten {
			if ct := strings.TrimSpace(cur.Type); ct != "" {
				contentType = ct
			}

			c.Header("Content-Type", contentType)
			c.Header("Cache-Control", "no-cache")
			c.Header("Connection", "keep-alive")
			c.Header("Access-Control-Allow-Origin", "*")
			headersWritten = true
		}

		if err := writeStreamChunk(ctx, c.Writer, cur.Data); err != nil {
			clientDisconnected = true
			log.Warn(ctx, "Failed to write binary stream chunk", log.Cause(err))

			return
		}
	}
}

func streamErrorStatus(err error) int {
	var quotaErr *orchestrator.QuotaExhaustedError
	if errors.As(err, &quotaErr) {
		return http.StatusServiceUnavailable
	}

	var respErr *llm.ResponseError
	if errors.As(err, &respErr) && respErr.StatusCode != 0 {
		return respErr.StatusCode
	}

	var httpErr *httpclient.Error
	if errors.As(err, &httpErr) && httpErr.StatusCode != 0 {
		return httpErr.StatusCode
	}

	return http.StatusInternalServerError
}

// FormatStreamError formats a stream error into an OpenAI-compatible JSON error object.
// When the error carries no upstream request id, the gateway's own request id from ctx
// is used so clients can always correlate an error event with the request log.
func FormatStreamError(ctx context.Context, err error) any {
	errType := "server_error"
	errCode := ""
	requestID := ""

	var quotaErr *orchestrator.QuotaExhaustedError
	if errors.As(err, &quotaErr) {
		return gin.H{
			"error": gin.H{
				"message": quotaErr.Error(),
				"type":    errTypeQuotaExhausted,
				"code":    errCodeQuotaExhausted,
			},
		}
	}

	var respErr *llm.ResponseError
	if errors.As(err, &respErr) {
		if respErr.Detail.Type != "" {
			errType = respErr.Detail.Type
		}

		errCode = respErr.Detail.Code
		requestID = respErr.Detail.RequestID

		return gin.H{
			"error": gin.H{
				"message": respErr.Detail.Message,
				"type":    errType,
				"code":    errCode,
			},
			"request_id": streamErrorRequestID(ctx, requestID),
		}
	}

	var httpErr *httpclient.Error
	if errors.As(err, &httpErr) && len(httpErr.Body) > 0 {
		if t := gjson.GetBytes(httpErr.Body, "error.type"); t.Exists() && t.Type == gjson.String && t.String() != "" {
			errType = t.String()
		}

		if c := gjson.GetBytes(httpErr.Body, "error.code"); c.Exists() && c.Type == gjson.String && c.String() != "" {
			errCode = c.String()
		}

		if rid := gjson.GetBytes(httpErr.Body, "request_id"); rid.Exists() && rid.Type == gjson.String && rid.String() != "" {
			requestID = rid.String()
		}
	}

	return gin.H{
		"error": gin.H{
			"message": orchestrator.ExtractErrorMessage(err),
			"type":    errType,
			"code":    errCode,
		},
		"request_id": streamErrorRequestID(ctx, requestID),
	}
}

// streamErrorRequestID returns the upstream request id when present, otherwise the
// gateway request id stored in ctx (the value echoed in the AH-Request-Id header).
func streamErrorRequestID(ctx context.Context, requestID string) string {
	if requestID != "" || ctx == nil {
		return requestID
	}

	if id, ok := contexts.GetRequestID(ctx); ok {
		return id
	}

	return ""
}

func wrapQuotaExhaustedAsResponseError(err error) error {
	if err == nil {
		return nil
	}

	var quotaErr *orchestrator.QuotaExhaustedError
	if errors.As(err, &quotaErr) {
		return &llm.ResponseError{
			StatusCode: http.StatusServiceUnavailable,
			Detail: llm.ErrorDetail{
				Message: quotaErr.Error(),
				Type:    errTypeQuotaExhausted,
				Code:    errCodeQuotaExhausted,
			},
		}
	}

	return err
}
