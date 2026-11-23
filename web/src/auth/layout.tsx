// The signed-out frame and its form helpers now live in v6/auth/layout.tsx.
// This path stays so the many screens that import FormError from here keep
// working; new code imports from '@/v6/auth/layout'.
export { AuthLayout, FormError, MIN_PASSWORD, PasswordHint } from '@/v6/auth/layout'
