'use client';

import { useEffect } from 'react';
import { z } from 'zod';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { Info } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Form, FormField, FormItem, FormLabel, FormMessage, FormControl, FormDescription } from '@/components/ui/form';
import { Input } from '@/components/ui/input';
import { useUpdateChannel } from '../data/channels';
import { Channel } from '../data/schema';
import { mergeChannelSettingsForUpdate } from '../utils/merge';

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  currentRow: Channel;
}

const numericField = z
  .union([z.number().int().nonnegative(), z.literal('')])
  .optional()
  .nullable();

// The message doubles as the key the field renders, so it stays translated instead of
// falling back to Zod's default (English) text.
const positiveNumericField = z
  .union([z.number().int().positive('maxInputTokensPositive'), z.literal('')])
  .optional()
  .nullable();

const rateLimitFormSchema = z
  .object({
    rpm: numericField,
    tpm: numericField,
    maxConcurrent: numericField,
    maxConcurrentPerUser: numericField,
    queueSize: numericField,
    queueTimeoutMs: numericField,
    minInputTokens: numericField,
    maxInputTokens: positiveNumericField,
  })
  .superRefine((values, ctx) => {
    const queueSize = values.queueSize;
    const maxConcurrent = values.maxConcurrent;

    if (typeof queueSize === 'number' && queueSize > 0) {
      if (typeof maxConcurrent !== 'number' || maxConcurrent <= 0) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['queueSize'],
          message: 'queueRequiresMaxConcurrent',
        });
      }
    }

    // A maximum below the minimum leaves no request that could use the channel.
    if (
      typeof values.minInputTokens === 'number' &&
      typeof values.maxInputTokens === 'number' &&
      values.maxInputTokens < values.minInputTokens
    ) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ['maxInputTokens'],
        message: 'maxInputTokensBelowMin',
      });
    }
  });

type RateLimitFormValues = z.infer<typeof rateLimitFormSchema>;

const emptyDefaults: RateLimitFormValues = {
  rpm: '',
  tpm: '',
  maxConcurrent: '',
  maxConcurrentPerUser: '',
  queueSize: '',
  queueTimeoutMs: '',
  minInputTokens: '',
  maxInputTokens: '',
};

function valuesFromChannel(currentRow: Channel): RateLimitFormValues {
  return {
    rpm: currentRow.settings?.rateLimit?.rpm ?? '',
    tpm: currentRow.settings?.rateLimit?.tpm ?? '',
    maxConcurrent: currentRow.settings?.rateLimit?.maxConcurrent ?? '',
    maxConcurrentPerUser: currentRow.settings?.rateLimit?.maxConcurrentPerUser ?? '',
    queueSize: currentRow.settings?.rateLimit?.queueSize ?? '',
    queueTimeoutMs: currentRow.settings?.rateLimit?.queueTimeoutMs ?? '',
    minInputTokens: currentRow.settings?.minInputTokens ?? '',
    maxInputTokens: currentRow.settings?.maxInputTokens ?? '',
  };
}

function normalize(value: number | '' | null | undefined): number | null {
  return value === '' || value == null ? null : value;
}

export function ChannelsRateLimitDialog({ open, onOpenChange, currentRow }: Props) {
  const { t } = useTranslation();
  const updateChannel = useUpdateChannel();

  const form = useForm<RateLimitFormValues>({
    resolver: zodResolver(rateLimitFormSchema),
    defaultValues: valuesFromChannel(currentRow),
    mode: 'onChange',
  });

  useEffect(() => {
    if (open) {
      form.reset(valuesFromChannel(currentRow));
    }
  }, [open, currentRow, form]);

  // Behavioural note: when MaxConcurrent is set without a Queue Size, the limiter
  // uses an unbounded blocking queue — excess requests wait for a free slot rather
  // than being rejected. Surface this so users understand the difference from
  // setting a Queue Size (bounded queue + HTTP 429 on overflow).
  const watchedMaxConcurrent = form.watch('maxConcurrent');
  const watchedQueueSize = form.watch('queueSize');
  const showUnboundedQueueHint =
    typeof watchedMaxConcurrent === 'number' && watchedMaxConcurrent > 0 && (typeof watchedQueueSize !== 'number' || watchedQueueSize <= 0);

  const onSubmit = async (values: RateLimitFormValues) => {
    try {
      const rateLimit = {
        rpm: normalize(values.rpm),
        tpm: normalize(values.tpm),
        maxConcurrent: normalize(values.maxConcurrent),
        maxConcurrentPerUser: normalize(values.maxConcurrentPerUser),
        queueSize: normalize(values.queueSize),
        queueTimeoutMs: normalize(values.queueTimeoutMs),
      };

      const allEmpty =
        rateLimit.rpm == null &&
        rateLimit.tpm == null &&
        rateLimit.maxConcurrent == null &&
        rateLimit.maxConcurrentPerUser == null &&
        rateLimit.queueSize == null &&
        rateLimit.queueTimeoutMs == null;

      const rateLimitValue = allEmpty ? null : rateLimit;

      const nextSettings = mergeChannelSettingsForUpdate(currentRow.settings, {
        rateLimit: rateLimitValue,
        minInputTokens: normalize(values.minInputTokens),
        maxInputTokens: normalize(values.maxInputTokens),
      });

      await updateChannel.mutateAsync({
        id: currentRow.id,
        input: {
          settings: nextSettings,
        },
      });
      toast.success(t('channels.messages.updateSuccess'));
      onOpenChange(false);
    } catch (_error) {
      toast.error(t('common.errors.internalServerError'));
    }
  };

  const renderNumericField = (name: keyof RateLimitFormValues, labelKey: string, placeholderKey: string, descriptionKey: string) => (
    <FormField
      control={form.control}
      name={name}
      render={({ field }) => (
        <FormItem>
          <FormLabel>{t(labelKey)}</FormLabel>
          <FormControl>
            <Input
              type='number'
              min={0}
              placeholder={t(placeholderKey)}
              value={field.value === '' || field.value == null ? '' : field.value}
              onChange={(e) => {
                const val = e.target.value;
                field.onChange(val === '' ? '' : parseInt(val, 10));
              }}
            />
          </FormControl>
          <FormDescription>{t(descriptionKey)}</FormDescription>
          <FormMessage />
        </FormItem>
      )}
    />
  );

  return (
    <Dialog
      open={open}
      onOpenChange={(state) => {
        if (!state) {
          form.reset(emptyDefaults);
        }
        onOpenChange(state);
      }}
    >
      <DialogContent className='max-h-[90vh] overflow-y-auto sm:max-w-2xl'>
        <DialogHeader className='text-left'>
          <DialogTitle>{t('channels.dialogs.rateLimit.title')}</DialogTitle>
          <DialogDescription>{t('channels.dialogs.rateLimit.description', { name: currentRow.name })}</DialogDescription>
        </DialogHeader>

        <div className='space-y-6'>
          <Card>
            <CardHeader>
              <CardTitle className='text-lg'>{t('channels.dialogs.rateLimit.config.title')}</CardTitle>
              <CardDescription>{t('channels.dialogs.rateLimit.config.description')}</CardDescription>
            </CardHeader>
            <CardContent className='space-y-4'>
              <Form {...form}>
                <form className='space-y-4'>
                  {renderNumericField(
                    'rpm',
                    'channels.dialogs.rateLimit.fields.rpm.label',
                    'channels.dialogs.rateLimit.fields.rpm.placeholder',
                    'channels.dialogs.rateLimit.fields.rpm.description'
                  )}

                  {renderNumericField(
                    'tpm',
                    'channels.dialogs.rateLimit.fields.tpm.label',
                    'channels.dialogs.rateLimit.fields.tpm.placeholder',
                    'channels.dialogs.rateLimit.fields.tpm.description'
                  )}

                  {renderNumericField(
                    'maxConcurrent',
                    'channels.dialogs.rateLimit.fields.maxConcurrent.label',
                    'channels.dialogs.rateLimit.fields.maxConcurrent.placeholder',
                    'channels.dialogs.rateLimit.fields.maxConcurrent.description'
                  )}

                  {renderNumericField(
                    'maxConcurrentPerUser',
                    'channels.dialogs.rateLimit.fields.maxConcurrentPerUser.label',
                    'channels.dialogs.rateLimit.fields.maxConcurrentPerUser.placeholder',
                    'channels.dialogs.rateLimit.fields.maxConcurrentPerUser.description'
                  )}

                  <FormField
                    control={form.control}
                    name='queueSize'
                    render={({ field, fieldState }) => (
                      <FormItem>
                        <FormLabel>{t('channels.dialogs.rateLimit.fields.queueSize.label')}</FormLabel>
                        <FormControl>
                          <Input
                            type='number'
                            min={0}
                            placeholder={t('channels.dialogs.rateLimit.fields.queueSize.placeholder')}
                            value={field.value === '' || field.value == null ? '' : field.value}
                            onChange={(e) => {
                              const val = e.target.value;
                              field.onChange(val === '' ? '' : parseInt(val, 10));
                            }}
                          />
                        </FormControl>
                        <FormDescription>{t('channels.dialogs.rateLimit.fields.queueSize.description')}</FormDescription>
                        {showUnboundedQueueHint && (
                          <div className='mt-1 flex items-start gap-2 rounded-md border border-blue-300 bg-blue-50 p-2 text-xs text-blue-900 dark:border-blue-700/50 dark:bg-blue-950/40 dark:text-blue-200'>
                            <Info className='mt-0.5 h-3.5 w-3.5 shrink-0' />
                            <span>{t('channels.dialogs.rateLimit.hints.unboundedQueue')}</span>
                          </div>
                        )}
                        {fieldState.error?.message === 'queueRequiresMaxConcurrent' ? (
                          <p className='text-destructive text-sm'>{t('channels.dialogs.rateLimit.errors.queueRequiresMaxConcurrent')}</p>
                        ) : (
                          <FormMessage />
                        )}
                      </FormItem>
                    )}
                  />

                  {renderNumericField(
                    'queueTimeoutMs',
                    'channels.dialogs.rateLimit.fields.queueTimeoutMs.label',
                    'channels.dialogs.rateLimit.fields.queueTimeoutMs.placeholder',
                    'channels.dialogs.rateLimit.fields.queueTimeoutMs.description'
                  )}
                </form>
              </Form>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className='text-lg'>{t('channels.dialogs.rateLimit.routing.title')}</CardTitle>
              <CardDescription>{t('channels.dialogs.rateLimit.routing.description')}</CardDescription>
            </CardHeader>
            <CardContent className='space-y-4'>
              <Form {...form}>
                <form className='space-y-4'>
                  {renderNumericField(
                    'minInputTokens',
                    'channels.dialogs.rateLimit.fields.minInputTokens.label',
                    'channels.dialogs.rateLimit.fields.minInputTokens.placeholder',
                    'channels.dialogs.rateLimit.fields.minInputTokens.description'
                  )}

                  <FormField
                    control={form.control}
                    name='maxInputTokens'
                    render={({ field, fieldState }) => (
                      <FormItem>
                        <FormLabel>{t('channels.dialogs.rateLimit.fields.maxInputTokens.label')}</FormLabel>
                        <FormControl>
                          <Input
                            type='number'
                            min={1}
                            placeholder={t('channels.dialogs.rateLimit.fields.maxInputTokens.placeholder')}
                            value={field.value === '' || field.value == null ? '' : field.value}
                            onChange={(e) => {
                              const val = e.target.value;
                              field.onChange(val === '' ? '' : parseInt(val, 10));
                            }}
                          />
                        </FormControl>
                        <FormDescription>{t('channels.dialogs.rateLimit.fields.maxInputTokens.description')}</FormDescription>
                        {fieldState.error?.message === 'maxInputTokensBelowMin' ? (
                          <p className='text-destructive text-sm'>{t('channels.dialogs.rateLimit.errors.maxInputTokensBelowMin')}</p>
                        ) : fieldState.error?.message === 'maxInputTokensPositive' ? (
                          <p className='text-destructive text-sm'>{t('channels.dialogs.rateLimit.errors.maxInputTokensPositive')}</p>
                        ) : (
                          <FormMessage />
                        )}
                      </FormItem>
                    )}
                  />
                </form>
              </Form>
            </CardContent>
          </Card>
        </div>

        <DialogFooter>
          <Button type='button' variant='outline' onClick={() => onOpenChange(false)}>
            {t('common.buttons.cancel')}
          </Button>
          <Button type='button' onClick={form.handleSubmit(onSubmit)} disabled={updateChannel.isPending || !form.formState.isValid}>
            {updateChannel.isPending ? t('common.buttons.saving') : t('common.buttons.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
