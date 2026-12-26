package core

import (
	"context"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
)

func (h *CoreServer) Register(ctx context.Context, req *corev1.RegisterRequestModel) (*corev1.AuthResponseModel, error) {
	user, err := h.Auth.Register(ctx, req.Username, req.Email, req.Password)
	if err != nil {
		return nil, err
	}

	return &corev1.AuthResponseModel{
		User: userDTO(user),
	}, nil
}

func (h *CoreServer) Login(ctx context.Context, req *corev1.LoginRequestModel) (*corev1.AuthResponseModelHeaders, error) {
	return h.authResponse(h.Auth.Login(ctx, req.Identifier, req.Password))
}

func (h *CoreServer) CompleteAccountSetup(ctx context.Context, req *corev1.CompleteAccountSetupRequestModel) (*corev1.AuthResponseModelHeaders, error) {
	return h.authResponse(h.Auth.CompleteAccountSetup(ctx, req.Identifier, req.CurrentPassword, req.NewPassword, req.Email.Or("")))
}

func (h *CoreServer) authResponse(user accessmodel.User, sessionID uuid.UUID, err error) (*corev1.AuthResponseModelHeaders, error) {
	if err != nil {
		return nil, err
	}

	return &corev1.AuthResponseModelHeaders{
		SetCookie: h.sessionCookie(sessionID),
		Response: corev1.AuthResponseModel{
			User:      userDTO(user),
			SessionID: corev1.NewOptUUID(sessionID),
		},
	}, nil
}

func (h *CoreServer) Logout(ctx context.Context) (*corev1.LogoutOK, error) {
	if session, err := middleware.GetSession(ctx); err == nil {
		if err := h.Auth.Logout(ctx, session.ID); err != nil {
			return nil, err
		}
	}

	return &corev1.LogoutOK{SetCookie: h.clearSessionCookie()}, nil
}

func (h *CoreServer) VerifyEmail(ctx context.Context, req *corev1.VerifyEmailRequestModel) (*corev1.VerifyEmailResponseHeaders, error) {
	user, sessionID, err := h.Auth.VerifyEmail(ctx, req.Token)
	if err != nil {
		return nil, err
	}

	var cookie corev1.OptString
	var sessOpt corev1.OptUUID
	if sessionID != uuid.Nil() {
		cookie = corev1.NewOptString(h.sessionCookie(sessionID))
		sessOpt = corev1.NewOptUUID(sessionID)
	}

	return &corev1.VerifyEmailResponseHeaders{
		SetCookie: cookie,
		Response: corev1.AuthResponseModel{
			User:      userDTO(user),
			SessionID: sessOpt,
		},
	}, nil
}

func (h *CoreServer) ResendVerification(ctx context.Context, req *corev1.ResendVerificationRequestModel) error {
	err := h.Auth.ResendVerificationEmail(ctx, req.Identifier)
	if err != nil {
		return err
	}

	return nil
}

func (h *CoreServer) ForgotPassword(ctx context.Context, req *corev1.ForgotPasswordRequestModel) error {
	err := h.Auth.ForgotPassword(ctx, req.Identifier)
	if err != nil {
		return err
	}

	return nil
}

func (h *CoreServer) ResetPassword(ctx context.Context, req *corev1.ResetPasswordRequestModel) error {
	err := h.Auth.ResetPassword(ctx, req.Token, req.Password)
	if err != nil {
		return err
	}

	return nil
}

func (h *CoreServer) ConfirmEmailChange(ctx context.Context, req *corev1.ConfirmEmailChangeRequestModel) error {
	err := h.Auth.ConfirmEmailChange(ctx, req.Token)
	if err != nil {
		return err
	}

	return nil
}
