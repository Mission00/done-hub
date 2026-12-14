import React, { useState } from 'react'
import PropTypes from 'prop-types'
import {
  Alert,
  Box,
  Button,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  TextField,
  Typography
} from '@mui/material'
import { useTranslation } from 'react-i18next'
import { API } from 'utils/api'

const OAuthInviteCodeDialog = ({
  open,
  onClose,
  onConfirm,
  provider
}) => {
  const { t } = useTranslation()
  const [inviteCode, setInviteCode] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  const handleSubmit = async() => {
    if (!inviteCode.trim()) {
      setError(t('registerForm.inviteCodeRequired'))
      return
    }

    setLoading(true)
    setError('')

    try {
      const response = await API.post('/api/oauth/invite_code', {
        invite_code: inviteCode.trim()
      })

      const { success, message } = response.data
      if (success) {
        onConfirm()
      } else {
        setError(message || t('login.inviteInvalid'))
      }
    } catch (err) {
      setError(t('common.unableServer'))
    } finally {
      setLoading(false)
    }
  }

  const getProviderName = (provider) => {
    const providerNames = {
      github: 'GitHub',
      oidc: 'OIDC',
      'smart-admin-center': 'Smart Admin Center',
      lark: '飞书',
      linuxdo: 'Linux Do',
      wechat: '微信'
    }
    return providerNames[provider] || provider
  }

  return (
    <Dialog
      open={open}
      onClose={onClose}
      maxWidth="sm"
      fullWidth
      disableEscapeKeyDown
    >
      <DialogTitle>
        <Typography variant="h6" component="div">
          {t('login.inviteTitle', { provider: getProviderName(provider) })}
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={{ mt: 1 }}>
          {t('login.invitePrompt')}
        </Typography>
      </DialogTitle>

      <Divider/>

      <DialogContent>
        <Box sx={{ pt: 2 }}>
          {error && (
            <Alert severity="error" sx={{ mb: 2 }}>
              {error}
            </Alert>
          )}

          <TextField
            fullWidth
            label={t('login.inviteCode')}
            value={inviteCode}
            onChange={(e) => {
              setInviteCode(e.target.value)
              setError('')
            }}
            margin="normal"
            required
            disabled={loading}
            autoFocus
          />
        </Box>
      </DialogContent>

      <DialogActions sx={{ px: 3, pb: 2 }}>
        <Button
          onClick={onClose}
          disabled={loading}
          color="inherit"
        >
          {t('common.cancel')}
        </Button>

        <Button
          onClick={handleSubmit}
          disabled={loading || !inviteCode.trim()}
          variant="contained"
          startIcon={loading ? <CircularProgress size={20}/> : null}
        >
          {loading ? t('common.processing') : t('login.inviteContinue')}
        </Button>
      </DialogActions>
    </Dialog>
  )
}

OAuthInviteCodeDialog.propTypes = {
  open: PropTypes.bool.isRequired,
  onClose: PropTypes.func.isRequired,
  onConfirm: PropTypes.func.isRequired,
  provider: PropTypes.string.isRequired
}

export default OAuthInviteCodeDialog
