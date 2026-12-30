package model

// SignIn supplies the public sign-in form.
type SignIn struct {
	// CSRFToken is the proof sent with the sign-in request.
	CSRFToken string
}
