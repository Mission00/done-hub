import { useState, useEffect, useRef } from 'react';
import PropTypes from 'prop-types';
import React from 'react';
import {
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  OutlinedInput,
  Button,
  InputLabel,
  Grid,
  InputAdornment,
  FormControl,
  FormHelperText
} from '@mui/material';
import { Formik } from 'formik';
import { useTranslation } from 'react-i18next';
import { showError, showSuccess } from 'utils/common';
import { useTheme } from '@mui/material/styles';
import * as Yup from 'yup';
import useRegister from 'hooks/useRegister';
import { API } from 'utils/api';
import Turnstile from 'react-turnstile';

const validationSchema = Yup.object().shape({
  email: Yup.string().email('registerForm.validEmailRequired').required('registerForm.emailRequired'),
  email_verification_code: Yup.string().required('registerForm.verificationCodeRequired')
});

const EmailModal = ({ open, initialEmail, onBound, handleClose, turnstileSiteKey, turnstileEnabled }) => {
  const { t } = useTranslation();
  const theme = useTheme();
  const [countdown, setCountdown] = useState(30);
  const [disableButton, setDisableButton] = useState(false);
  const { sendVerificationCode } = useRegister();
  const [loading, setLoading] = useState(false);
  const [turnstileToken, setTurnstileToken] = useState('');
  const turnstileRef = useRef();

  const submit = async (values, { setErrors, setStatus, setSubmitting }) => {
    setLoading(true);
    setSubmitting(true);
    try {
      const res = await API.get('/api/oauth/email/bind', { params: { email: values.email, code: values.email_verification_code } });
      const { success, message } = res.data;
      if (success) {
        showSuccess(t('common.bindOk'));
        setSubmitting(false);
        setStatus({ success: true });
        handleClose();
        onBound();
      } else {
        showError(message);
        setErrors({ submit: message });
      }
    } catch (error) {
      console.log(error);
    }
    setLoading(false);
  };

  useEffect(() => {
    let countdownInterval = null;
    if (disableButton && countdown > 0) {
      countdownInterval = setInterval(() => {
        setCountdown(countdown - 1);
      }, 1000);
    } else if (countdown === 0) {
      setDisableButton(false);
      setCountdown(30);
    }
    return () => clearInterval(countdownInterval); // Clean up on unmount
  }, [disableButton, countdown]);

  const handleSendCode = async (email) => {
    if (email === '') {
      showError(t('registerForm.enterEmail'));
      return;
    }
    if (turnstileEnabled && turnstileToken === '') {
      showError(t('registerForm.turnstileError'));
      return;
    }
    setDisableButton(true);
    setLoading(true);
    const { success, message } = await sendVerificationCode(email, turnstileToken);
    setLoading(false);
    if (turnstileEnabled && turnstileRef.current) {
      turnstileRef.current.reset();
      setTurnstileToken('');
    }
    if (!success) {
      setDisableButton(false);
      showError(message);
      return;
    }
  };

  return (
    <Dialog open={open} onClose={handleClose}>
      <DialogTitle>{t('profilePage.bindEmail')}</DialogTitle>
      <DialogContent>
        <Grid container direction="column" alignItems="center">
          <Formik
            initialValues={{
              email: initialEmail,
              email_verification_code: ''
            }}
            enableReinitialize
            validationSchema={validationSchema}
            onSubmit={submit}
          >
            {({ errors, touched, handleBlur, handleChange, handleSubmit, values }) => (
              <form noValidate onSubmit={handleSubmit}>
                <FormControl fullWidth error={Boolean(touched.email && errors.email)} sx={{ ...theme.typography.customInput }}>
                  <InputLabel htmlFor="email">Email</InputLabel>
                  <OutlinedInput
                    id="email"
                    type="text"
                    value={values.email}
                    name="email"
                    onBlur={handleBlur}
                    onChange={handleChange}
                    endAdornment={
                      <InputAdornment position="end">
                        <Button
                          variant="contained"
                          color="primary"
                          onClick={() => handleSendCode(values.email)}
                          disabled={disableButton || loading}
                        >
                          {disableButton ? t('registerForm.resendCode', { countdown }) : t('registerForm.getCode')}
                        </Button>
                      </InputAdornment>
                    }
                    inputProps={{}}
                  />
                  {touched.email && errors.email && (
                    <FormHelperText error id="helper-email">
                      {t(errors.email)}
                    </FormHelperText>
                  )}
                </FormControl>
                <FormControl
                  fullWidth
                  error={Boolean(touched.email_verification_code && errors.email_verification_code)}
                  sx={{ ...theme.typography.customInput }}
                >
                  <InputLabel htmlFor="email_verification_code">{t('common.verificationCode')}</InputLabel>
                  <OutlinedInput
                    id="email_verification_code"
                    type="text"
                    value={values.email_verification_code}
                    name="email_verification_code"
                    onBlur={handleBlur}
                    onChange={handleChange}
                    inputProps={{}}
                  />
                  {touched.email_verification_code && errors.email_verification_code && (
                    <FormHelperText error id="helper-email_verification_code">
                      {t(errors.email_verification_code)}
                    </FormHelperText>
                  )}
                </FormControl>
                {turnstileEnabled && (
                  <Turnstile
                    sitekey={turnstileSiteKey}
                    ref={turnstileRef}
                    onVerify={(token) => {
                      setTurnstileToken(token);
                    }}
                  />
                )}
                <DialogActions>
                  <Button onClick={handleClose}>{t('common.cancel')}</Button>
                  <Button disableElevation disabled={loading} type="submit" variant="contained" color="primary">
                    {t('common.submit')}
                  </Button>
                </DialogActions>
              </form>
            )}
          </Formik>
        </Grid>
      </DialogContent>
    </Dialog>
  );
};

export default EmailModal;

EmailModal.propTypes = {
  open: PropTypes.bool,
  initialEmail: PropTypes.string.isRequired,
  onBound: PropTypes.func.isRequired,
  handleClose: PropTypes.func,
  turnstileSiteKey: PropTypes.string,
  turnstileEnabled: PropTypes.bool
};
