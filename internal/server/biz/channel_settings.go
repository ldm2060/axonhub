package biz

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/ldm2060/axonhub/internal/authz"
	"github.com/ldm2060/axonhub/internal/ent"
	"github.com/ldm2060/axonhub/internal/ent/channel"
	"github.com/ldm2060/axonhub/internal/objects"
	"github.com/ldm2060/axonhub/internal/scopes"
	"github.com/ldm2060/axonhub/llm/httpclient"
)

// UpdateChannelSettingsInput patches a channel's settings. Only fields present
// in the request are applied: absent fields keep their stored values, so a
// caller can change one setting without resubmitting the whole object. Nested
// objects replace the stored value as a whole.
//
// Unlike updateChannel's settings input, which maps onto the stored struct and
// therefore cannot distinguish an absent field from a zero value, every field
// here is a pointer (or a slice, where nil means absent and an explicitly empty
// list means "clear"), so field presence survives the GraphQL boundary. This
// mirrors the merge the admin UI performs client-side
// (mergeChannelSettingsForUpdate) and makes those semantics available to
// direct GraphQL callers.
type UpdateChannelSettingsInput struct {
	Realtime                    *objects.ChannelRealtimeConfig        `json:"realtime"`
	ExtraModelPrefix            *string                               `json:"extraModelPrefix"`
	ModelMappings               []objects.ModelMapping                `json:"modelMappings"`
	AutoTrimedModelPrefixes     []string                              `json:"autoTrimedModelPrefixes"`
	HideOriginalModels          *bool                                 `json:"hideOriginalModels"`
	HideMappedModels            *bool                                 `json:"hideMappedModels"`
	LowercaseModelID            *bool                                 `json:"lowercaseModelId"`
	Proxy                       *httpclient.ProxyConfig               `json:"proxy"`
	TransformOptions            *objects.TransformOptions             `json:"transformOptions"`
	HeaderOverrideOperations    []objects.OverrideOperation           `json:"headerOverrideOperations"`
	BodyOverrideOperations      []objects.OverrideOperation           `json:"bodyOverrideOperations"`
	PassThroughUserAgent        *bool                                 `json:"passThroughUserAgent"`
	SyncModelPrices             *bool                                 `json:"syncModelPrices"`
	PreferResponsesWebSocket    *bool                                 `json:"preferResponsesWebSocket"`
	PassThroughBody             *bool                                 `json:"passThroughBody"`
	RateLimit                   *objects.ChannelRateLimit             `json:"rateLimit"`
	RetryableStatusCodes        []int                                 `json:"retryableStatusCodes"`
	RetryableErrorPatterns      []objects.RetryableErrorPattern       `json:"retryableErrorPatterns"`
	ModelProtocols              []objects.ModelProtocol               `json:"modelProtocols"`
	APIKeyStrategy              *string                               `json:"apiKeyStrategy"`
	APIKeyRoundRobinSwitchAfter *int                                  `json:"apiKeyRoundRobinSwitchAfter"`
	ProviderQuota               *objects.ChannelProviderQuotaSettings `json:"providerQuota"`
	QuotaRoutingMode            *objects.QuotaRoutingMode             `json:"quotaRoutingMode"`
	Pooling                     *objects.ChannelPoolingConfig         `json:"pooling"`
}

// Apply returns the settings that result from applying the patch to base.
// Fields absent from the patch keep the stored values. A nil receiver is a
// no-op patch, and a nil base starts from the zero settings.
func (i *UpdateChannelSettingsInput) Apply(base *objects.ChannelSettings) objects.ChannelSettings {
	merged := objects.ChannelSettings{}
	if base != nil {
		merged = *base
	}

	if i == nil {
		return merged
	}
	if i.Realtime != nil {
		merged.Realtime = i.Realtime
	}

	if i.ExtraModelPrefix != nil {
		merged.ExtraModelPrefix = *i.ExtraModelPrefix
	}
	if i.ModelMappings != nil {
		merged.ModelMappings = i.ModelMappings
	}
	if i.AutoTrimedModelPrefixes != nil {
		merged.AutoTrimedModelPrefixes = i.AutoTrimedModelPrefixes
	}
	if i.HideOriginalModels != nil {
		merged.HideOriginalModels = *i.HideOriginalModels
	}
	if i.HideMappedModels != nil {
		merged.HideMappedModels = *i.HideMappedModels
	}
	if i.LowercaseModelID != nil {
		merged.LowercaseModelID = *i.LowercaseModelID
	}
	if i.Proxy != nil {
		merged.Proxy = i.Proxy
	}
	if i.TransformOptions != nil {
		merged.TransformOptions = *i.TransformOptions
	}
	if i.HeaderOverrideOperations != nil {
		merged.HeaderOverrideOperations = i.HeaderOverrideOperations
	}
	if i.BodyOverrideOperations != nil {
		merged.BodyOverrideOperations = i.BodyOverrideOperations
	}
	if i.PassThroughUserAgent != nil {
		merged.PassThroughUserAgent = i.PassThroughUserAgent
	}
	if i.SyncModelPrices != nil {
		merged.SyncModelPrices = *i.SyncModelPrices
	}
	if i.PreferResponsesWebSocket != nil {
		merged.PreferResponsesWebSocket = *i.PreferResponsesWebSocket
	}
	if i.PassThroughBody != nil {
		merged.PassThroughBody = i.PassThroughBody
	}
	if i.RateLimit != nil {
		merged.RateLimit = i.RateLimit
	}
	if i.RetryableStatusCodes != nil {
		merged.RetryableStatusCodes = i.RetryableStatusCodes
	}
	if i.RetryableErrorPatterns != nil {
		merged.RetryableErrorPatterns = i.RetryableErrorPatterns
	}
	if i.ModelProtocols != nil {
		merged.ModelProtocols = i.ModelProtocols
	}
	if i.APIKeyStrategy != nil {
		merged.APIKeyStrategy = i.APIKeyStrategy
	}
	if i.APIKeyRoundRobinSwitchAfter != nil {
		merged.APIKeyRoundRobinSwitchAfter = i.APIKeyRoundRobinSwitchAfter
	}
	if i.ProviderQuota != nil {
		merged.ProviderQuota = i.ProviderQuota
	}
	if i.QuotaRoutingMode != nil {
		merged.QuotaRoutingMode = *i.QuotaRoutingMode
	}
	if i.Pooling != nil {
		merged.Pooling = i.Pooling
	}

	return merged
}

// ValidatePoolingSettings checks a channel's pooling config. Only an enabled
// config is strictly validated, so disabling pooling never fails on legacy or
// half-edited values, and a disabled config keeps its members for re-enabling.
func ValidatePoolingSettings(settings *objects.ChannelSettings) error {
	if settings == nil || settings.Pooling == nil || !settings.Pooling.Enabled {
		return nil
	}

	cfg := settings.Pooling
	if !objects.IsValidPoolingWindow(cfg.Window) {
		return fmt.Errorf("unknown pooling window %q", cfg.Window)
	}
	if cfg.MonitorID <= 0 {
		return fmt.Errorf("pooling requires a bound usage monitor")
	}

	seen := make(map[int]struct{}, len(cfg.Members))
	sum := 0.0
	for _, m := range cfg.Members {
		if m.UserID <= 0 {
			return fmt.Errorf("pooling member has an invalid user id")
		}
		if _, dup := seen[m.UserID]; dup {
			return fmt.Errorf("pooling member %d appears more than once", m.UserID)
		}
		seen[m.UserID] = struct{}{}
		if m.SharePct <= 0 || m.SharePct > 100 {
			return fmt.Errorf("pooling member %d share must be within (0, 100]", m.UserID)
		}
		sum += m.SharePct
	}
	if sum > 100+1e-9 {
		return fmt.Errorf("pooling shares sum to %.2f%%, exceeding 100%%", sum)
	}
	return nil
}

// syncPoolingSharedWith adds pooling members to the channel's shared_with list
// (add-only) and promotes a private channel to shared: a member needs the
// channel shared to route through it at all, and visible ≠ usable means the
// visibility side must move too. Members removed from the pool keep their
// share-dialog membership; the owner removes them there.
func (svc *ChannelService) syncPoolingSharedWith(ctx context.Context, channelID int, cfg *objects.ChannelPoolingConfig) error {
	if cfg == nil || !cfg.Enabled || len(cfg.Members) == 0 {
		return nil
	}

	existing, err := authz.RunWithScopeDecision(ctx, scopes.ScopeWriteChannels, func(queryCtx context.Context) (*ent.Channel, error) {
		return svc.entFromContext(queryCtx).Channel.Query().
			Where(channel.IDEQ(channelID)).
			Select(channel.FieldOwnerID, channel.FieldSharedWith, channel.FieldVisibility).
			Only(queryCtx)
	})
	if err != nil {
		return fmt.Errorf("failed to load channel for pooling share sync: %w", err)
	}

	sharedWith := existing.SharedWith
	changed := false
	for _, m := range cfg.Members {
		if m.UserID == existing.OwnerID {
			continue
		}
		if !slices.Contains(sharedWith, m.UserID) {
			sharedWith = append(sharedWith, m.UserID)
			changed = true
		}
	}
	if !changed {
		return nil
	}

	visibility := existing.Visibility
	if visibility == channel.VisibilityPrivate {
		visibility = channel.VisibilityShared
	}
	if _, err := svc.entFromContext(ctx).Channel.UpdateOneID(channelID).
		SetSharedWith(sharedWith).
		SetVisibility(visibility).
		Save(ctx); err != nil {
		return fmt.Errorf("failed to add pooling members to shared_with: %w", err)
	}
	svc.asyncReloadChannels()
	return nil
}

// channelExpectedVersionKey carries the updated-at version a guarded channel
// update must be optimistic-locked against. It is set by read-merge-write
// callers via withChannelExpectedVersion and consumed by UpdateChannel; it
// never crosses an API boundary.
type channelExpectedVersionKey struct{}

// withChannelExpectedVersion returns a context whose channel updates are
// optimistic-locked against the given version: UpdateChannel fails with
// ErrChannelUpdatedConcurrently when the stored version differs, so the
// caller can detect the conflict and re-merge.
func withChannelExpectedVersion(ctx context.Context, updatedAt time.Time) context.Context {
	return context.WithValue(ctx, channelExpectedVersionKey{}, &updatedAt)
}

// UpdateChannelSettings applies a partial settings patch to a channel and
// returns the updated channel. The patch is merged onto the stored settings
// and then flows through UpdateChannel, so it is subject to the same
// validation, normalization and optimistic locking as a full settings update.
//
// The merge is guarded by optimistic locking on the version the patch was
// merged against: when a concurrent update commits in between, the update
// fails and the merge is retried against the new snapshot, so two concurrent
// patches to different fields both survive instead of the last write silently
// erasing the other.
func (svc *ChannelService) UpdateChannelSettings(ctx context.Context, id int, input *UpdateChannelSettingsInput) (*ent.Channel, error) {
	// Serialize same-process patches before the optimistic read/merge/write
	// cycle. The database version guard still protects against other processes
	// and non-settings channel mutations.
	settingsLock := &svc.channelSettingsLocks[uint(id)%uint(len(svc.channelSettingsLocks))]
	settingsLock.Lock()
	defer settingsLock.Unlock()

	// Each conflict round lets at least one patch commit, so a handful of
	// attempts resolves any realistic contention; the bound keeps a pathologically
	// contended channel from retrying forever.
	const maxMergeAttempts = 16

	var lastErr error
	for attempt := range maxMergeAttempts {
		// Read the stored settings under the write scope: callers may hold
		// write_channels without read_channels, and this internal read is
		// required to preserve the patch semantics. It does not expose
		// channel data.
		existing, err := authz.RunWithScopeDecision(ctx, scopes.ScopeWriteChannels, func(queryCtx context.Context) (*ent.Channel, error) {
			return svc.entFromContext(queryCtx).Channel.Query().
				Where(channel.IDEQ(id)).
				Select(channel.FieldSettings, channel.FieldUpdatedAt).
				Only(queryCtx)
		})
		if err != nil {
			return nil, fmt.Errorf("failed to load channel settings: %w", err)
		}

		merged := input.Apply(existing.Settings)

		updated, err := svc.UpdateChannel(withChannelExpectedVersion(ctx, existing.UpdatedAt), id, &ent.UpdateChannelInput{Settings: &merged})
		if err == nil {
			if err := svc.syncPoolingSharedWith(ctx, id, merged.Pooling); err != nil {
				return nil, err
			}
			return updated, nil
		}

		// A concurrent-update conflict means the channel changed between the
		// read and the write: re-read and re-merge the patch. The read above
		// already proved the channel exists, so a conflict on the last attempt
		// is reported as-is.
		if errors.Is(err, ErrChannelUpdatedConcurrently) {
			lastErr = err
			if attempt == maxMergeAttempts-1 {
				break
			}

			// Back off so concurrent callers do not retry in lockstep and
			// repeatedly choose the same winner.
			timer := time.NewTimer(time.Duration(1<<min(attempt, 5)) * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
			continue
		}

		return nil, err
	}

	return nil, lastErr
}
