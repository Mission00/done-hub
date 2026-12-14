import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import React, { useEffect, useRef, useState } from 'react';
import PropTypes from 'prop-types';
import { onOIDCAuthClicked, onSmartAdminCenterAuthClicked, showError } from 'utils/common';
import useLogin from 'hooks/useLogin';

// material-ui
import { useTheme } from '@mui/material/styles';
import { Grid, Stack, Typography, useMediaQuery, CircularProgress } from '@mui/material';

// project imports
import AuthWrapper from '../AuthWrapper';
import AuthCardWrapper from '../AuthCardWrapper';
import Logo from 'ui-component/Logo';
import { useTranslation } from 'react-i18next';
import OAuthInviteCodeDialog from 'components/OAuthInviteCodeDialog';

// assets

// ================================|| AUTH3 - LOGIN ||================================ //

const OIDCOAuth = ({ provider = 'oidc' }) => {
  const isSmartAdminCenter = provider === 'smart-admin-center';
  const { t } = useTranslation();
  const theme = useTheme();
  const matchDownSM = useMediaQuery(theme.breakpoints.down('md'));

  const [searchParams] = useSearchParams();
  const [prompt, setPrompt] = useState(t('common.processing'));
  const [showInviteDialog, setShowInviteDialog] = useState(false);
  const { oidcLogin } = useLogin();

  const navigate = useNavigate();
  const submitted = useRef(false);

  useEffect(() => {
    // 授权码只能兑换一次，防止重复执行 effect 时再次提交。
    if (submitted.current) return;
    submitted.current = true;
    const code = searchParams.get('code');
    const state = searchParams.get('state');
    const error = searchParams.get('error');

    oidcLogin(code, state, provider, error).then(({ success, message }) => {
      if (success) return;
      if (message?.startsWith('NEED_INVITE_CODE:')) {
        setPrompt(message.substring('NEED_INVITE_CODE:'.length) || t('registerForm.inviteCodeRequired'));
        setShowInviteDialog(true);
        return;
      }
      if (message) showError(message);
      setPrompt(t('login.oidcError'));
      setTimeout(() => navigate('/login', { replace: true }), 2000);
    });
  }, [navigate, oidcLogin, provider, searchParams, t]);

  // 验证邀请码后重新发起授权，使用新的 state 和授权码。
  const handleInviteCodeConfirm = async () => {
    setShowInviteDialog(false);
    setPrompt(t('common.processing'));
    if (isSmartAdminCenter) {
      const started = await onSmartAdminCenterAuthClicked();
      if (!started) navigate('/login', { replace: true });
    } else {
      onOIDCAuthClicked();
    }
  };

  // 处理邀请码对话框关闭
  const handleInviteCodeClose = () => {
    setShowInviteDialog(false);
    navigate('/login', { replace: true });
  };

  return (
    <>
      <AuthWrapper redirectIfLoggedIn={!isSmartAdminCenter}>
        <Grid container direction="column" justifyContent="flex-end">
          <Grid item xs={12}>
            <Grid container justifyContent="center" alignItems="center" sx={{ minHeight: 'calc(100vh - 136px)' }}>
              <Grid item sx={{ m: { xs: 1, sm: 3 }, mb: 0 }}>
                <AuthCardWrapper>
                  <Grid container spacing={2} alignItems="center" justifyContent="center">
                    <Grid item sx={{ mb: 3 }}>
                      <Link to="#">
                        <Logo />
                      </Link>
                    </Grid>
                    <Grid item xs={12}>
                      <Grid container direction={matchDownSM ? 'column-reverse' : 'row'} alignItems="center" justifyContent="center">
                        <Grid item>
                          <Stack alignItems="center" justifyContent="center" spacing={1}>
                            <Typography color={theme.palette.primary.main} gutterBottom variant={matchDownSM ? 'h3' : 'h2'}>
                              {t(isSmartAdminCenter ? 'login.smartAdminCenterLogin' : 'login.oidcLogin')}
                            </Typography>
                          </Stack>
                        </Grid>
                      </Grid>
                    </Grid>
                    <Grid item xs={12} container direction="column" justifyContent="center" alignItems="center" style={{ height: '200px' }}>
                      <CircularProgress />
                      <Typography variant="h3" paddingTop={'20px'}>
                        {prompt}
                      </Typography>
                    </Grid>
                  </Grid>
                </AuthCardWrapper>
              </Grid>
            </Grid>
          </Grid>
        </Grid>
      </AuthWrapper>

      {/* 邀请码对话框 */}
      <OAuthInviteCodeDialog
        open={showInviteDialog}
        onClose={handleInviteCodeClose}
        onConfirm={handleInviteCodeConfirm}
        provider={provider}
      />
    </>
  );
};

OIDCOAuth.propTypes = {
  provider: PropTypes.oneOf(['oidc', 'smart-admin-center'])
};

export default OIDCOAuth;
