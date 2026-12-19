// 职责: 渲染登录页并提供 API key 自助用量入口。
// 关联文件:
//   frontend/src/routes/(auth)/sign-in.tsx
//   frontend/src/features/apikeys/self-usage/index.tsx
//   frontend/src/locales/en/apikeys.json
//   frontend/src/locales/zh-CN/apikeys.json
// 遵循的 Rules:
//   .agents/rules/frontend-general.md
import { useEffect } from 'react';
import { Link, useSearch } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import AuthLayout from '../auth-layout';
import TwoColumnAuth from '../components/two-column-auth';
import AnimatedLineBackground from './components/animated-line-background';
import { UserAuthForm } from './components/user-auth-form';

export default function SignIn() {
  const { t } = useTranslation();
  const { redirect } = useSearch({ from: '/(auth)/sign-in' });

  useEffect(() => {
    const searchParams = new URLSearchParams(window.location.search);
    const verified = searchParams.get('verified');
    const pending = searchParams.get('pending');

    if (verified === '1' && pending === '1') {
      toast.info(t('auth.signIn.verificationPending'));
    } else if (verified === '1') {
      toast.success(t('auth.signIn.verificationSuccess'));
    } else if (verified === '0') {
      toast.error(t('auth.signIn.verificationFailed'));
    }

    // Clean URL params after showing toast
    if (verified) {
      window.history.replaceState({}, '', '/sign-in');
    }
  }, [t]);

  return (
    <AuthLayout>
      <div data-testid='sign-in-animation-layer'>
        <AnimatedLineBackground key='optimized-layout' />
      </div>
      <TwoColumnAuth
        title={t('auth.signIn.title')}
        description={t('auth.signIn.subtitle')}
        rightFooter={<p className='text-xs leading-relaxed text-slate-500 sm:text-sm'>{t('auth.signIn.footer.agreement')}</p>}
      >
        <div className='space-y-4'>
          <UserAuthForm redirect={redirect} />
          <p className='text-center text-sm'>
            <Link to='/api-key-usage' className='text-primary underline-offset-4 hover:underline' data-testid='sign-in-api-key-usage-link'>
              {t('apiKeyUsage.form.submit')}
            </Link>
          </p>
        </div>
      </TwoColumnAuth>
    </AuthLayout>
  );
}
