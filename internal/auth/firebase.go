package auth

import (
	"context"

	firebase "firebase.google.com/go/v4"
	firebaseauth "firebase.google.com/go/v4/auth"
)

// NewClient creates a verifier for ID tokens issued by the configured project.
func NewClient(ctx context.Context, projectID string) (*firebaseauth.Client, error) {
	app, err := firebase.NewApp(ctx, &firebase.Config{ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	return app.Auth(ctx)
}

// VerifyUID は、有効なFirebase IDトークンからユーザーのUIDを取得する。
func VerifyUID(ctx context.Context, client *firebaseauth.Client, idToken string) (string, error) {
	token, err := client.VerifyIDToken(ctx, idToken)
	if err != nil {
		return "", err
	}
	return token.UID, nil
}
