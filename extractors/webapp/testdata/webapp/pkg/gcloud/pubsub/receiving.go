package pubsub

// DecodeAndValidatePushMsg checks a push message's signature: an
// authenticator, though it fails with InvalidInput. Since webapp's
// b8a2b80e6d7 it reaches the secret two calls down, as here.
func DecodeAndValidatePushMsg(ctx context.Context, r *http.Request) ([]byte, error) {
	msg, err := DecodeAndValidatePushMsgWithMetadata(ctx, r)
	if err != nil {
		return nil, err
	}
	return msg.Data, nil
}

// DecodeAndValidatePushMsgWithMetadata decodes and checks the message.
func DecodeAndValidatePushMsgWithMetadata(ctx context.Context, r *http.Request) (*PushMessage, error) {
	var msg PushMessage
	if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
		return nil, errors.InvalidInput("Could not decode body", err)
	}
	expected, err := computeSignature(ctx, msg.Data)
	if err != nil || msg.Signature != expected {
		return nil, errors.InvalidInput("Invalid pubsub message signature")
	}
	return &msg, nil
}

// Decode reads no secret: not an authenticator.
func Decode(r *http.Request) ([]byte, error) {
	return io.ReadAll(r.Body)
}
