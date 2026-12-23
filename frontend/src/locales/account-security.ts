export const accountSecurityMessages = {
  'zh-TW': {
    forgotPassword: '忘記密碼', // NOSONAR - localized UI copy, not a credential.
    passwordResetAvailableDesc: '我們會寄送安全的密碼重設連結給你。若透過 OIDC 或 Email OTP 登入，也可以用這個流程建立本機密碼。', // NOSONAR - localized UI copy, not a credential.
    resetEmailRequestFailed: '目前無法寄出密碼重設信，請稍後再試。',
    resetCompleted: '密碼已更新，請使用新密碼登入。',
    resetAvailable: '密碼重設目前可用。',
    passwordResetNeedsConfiguration: '重設信需要啟用此開關、PocketBase 密碼登入、有效的應用程式網址及 SMTP 郵件設定。', // NOSONAR - localized UI copy, not a credential.
    allowCredentialReset: '允許密碼重設與建立本機密碼',
    allowPasswordResetHelp: '開啟後，使用 OIDC 或 Email OTP 的帳號也能透過已驗證信箱設定第一組本機密碼。連結仍由 PocketBase 簽發與驗證。', // NOSONAR - localized UI copy, not a credential.
    newPassword: '新密碼', // NOSONAR - localized UI copy, not a credential.
    confirmNewPassword: '再次輸入新密碼', // NOSONAR - localized UI copy, not a credential.
    chooseNewPassword: '設定新密碼', // NOSONAR - localized UI copy, not a credential.
    currentPassword: '目前密碼', // NOSONAR - localized UI copy, not a credential.
    setNewPassword: '更新密碼', // NOSONAR - localized UI copy, not a credential.
    accountLinkExpired: '連結無效或已過期。請重新申請連結後再試。',
    requestNewResetLink: '重新申請密碼重設連結',
    otpMfaMustUseFirstFactor: '此帳號要求第二步驗證，請改用密碼或第三方登入後完成驗證。',
    otpResendCaptchaHelp: '每次重新寄送驗證碼都需要完成反機器人驗證。',
    newLoginEmail: '新的登入 Email',
    emailChangePasswordHelp: '確認變更時需輸入目前的本機密碼。若你只使用 OIDC 或 OTP，請先設定本機密碼。', // NOSONAR - localized UI copy, not a credential.
    sendEmailChange: '寄送 Email 變更確認信',
    emailChangeSent: '確認信已寄到新的 Email。請開啟信中連結完成變更。',
    confirmEmailChange: '確認 Email 變更',
    emailChangeCompleted: '登入 Email 已變更。請使用新 Email 重新登入。',
    emailChangeRequestFailed: '目前無法寄出 Email 變更確認信，請確認 Email 並再試一次。',
    requestNewEmailChange: '重新申請 Email 變更',
  },
  en: {
    forgotPassword: 'Forgot password?',
    passwordResetAvailableDesc: 'We will email you a secure password-reset link. Accounts that use OIDC or email OTP can also use this flow to create a local password.',
    resetEmailRequestFailed: 'We could not send a password-reset email. Please try again later.',
    resetCompleted: 'Your password has been updated. Sign in with your new password.',
    resetAvailable: 'Password reset is available.',
    passwordResetNeedsConfiguration: 'Password reset requires this setting, PocketBase password auth, a valid application URL, and SMTP mail delivery.',
    allowCredentialReset: 'Allow password reset and local password setup',
    allowPasswordResetHelp: 'When enabled, OIDC and email OTP accounts can set their first local password through their verified email. PocketBase signs and validates the reset link.',
    newPassword: 'New password',
    confirmNewPassword: 'Confirm new password',
    chooseNewPassword: 'Set a new password',
    currentPassword: 'Current password',
    setNewPassword: 'Update password',
    accountLinkExpired: 'This link is invalid or has expired. Request a new link and try again.',
    requestNewResetLink: 'Request a new password-reset link',
    otpMfaMustUseFirstFactor: 'This account requires a second step. Restart with your password or a sign-in provider to continue.',
    otpResendCaptchaHelp: 'Complete anti-bot verification each time you resend a code.',
    newLoginEmail: 'New sign-in email',
    emailChangePasswordHelp: 'You will need your current local password to confirm the change. If you only use OIDC or OTP, set a local password first.',
    sendEmailChange: 'Send email-change confirmation',
    emailChangeSent: 'A confirmation email was sent to the new address. Open its link to finish the change.',
    confirmEmailChange: 'Confirm email change',
    emailChangeCompleted: 'Your sign-in email has changed. Sign in again with the new address.',
    emailChangeRequestFailed: 'We could not send the email-change confirmation. Check the address and try again.',
    requestNewEmailChange: 'Request another email change',
  },
} as const
