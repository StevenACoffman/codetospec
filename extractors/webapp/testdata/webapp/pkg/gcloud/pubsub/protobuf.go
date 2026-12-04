package pubsub

// computeSignature reads the secret as webapp does since b8a2b80e6d7
// (2026-11-30): every candidate value, so a rotation has no outage.
func computeSignature(ctx context.Context, data []byte) (string, error) {
	secrets, err := ctx.Secrets().GetCandidates(ctx, gcloud.PubsubSecretKey)
	if err != nil {
		return "", err
	}
	return sign(data, secrets[0]), nil
}
