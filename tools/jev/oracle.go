package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	json "github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/jev/internal/effort"
)

// jevTimeout bounds the one call a launch makes to Jev. A launch waits for it,
// so it must be short.
const jevTimeout = 5 * time.Second

// maxAnswer bounds how much of a reply is read. A broken or hostile reply must
// not be able to use up this machine's memory.
const maxAnswer = 1 << 20

// oracle asks the Jev endpoint.
type oracle struct {
	url    string
	client *http.Client
}

func newOracle() oracle {
	return oracle{url: effort.URL, client: &http.Client{
		Timeout: jevTimeout,
		// Never follow a redirect. The default client would send the body
		// again, and the key with it whenever the new address is the same
		// host or a subdomain of it. The Jev API answers at one address, so a
		// redirect is an answer we cannot use, not a detour to take.
		CheckRedirect: noRedirect,
	}}
}

// noRedirect hands the redirect itself back as the answer, so Ask sees the
// status and refuses it.
func noRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

// The errors this adapter returns. They are shown to the user, so none of them
// carries a reply's headers or body: an upstream error may echo the key back.
// Each is shown as written, so each opens with Jev's own name.
var (
	errAsk     = errors.New("Jev could not be reached")      //nolint:staticcheck // ST1005: Jev is the service's name.
	errAnswer  = errors.New("Jev sent no usable answer")     //nolint:staticcheck // ST1005: Jev is the service's name.
	errTooBig  = errors.New("Jev sent more than this reads") //nolint:staticcheck // ST1005: Jev is the service's name.
	errRefused = errors.New("Jev refused the request")       //nolint:staticcheck // ST1005: Jev is the service's name.
)

// Ask posts one question and reads the answers.
func (o oracle) Ask(body effort.Request, key string) (effort.Answers, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, errAnswer
	}
	ctx, cancel := context.WithTimeout(context.Background(), jevTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url, bytes.NewReader(payload))
	if err != nil {
		return nil, errAsk
	}
	request.Header.Set("Authorization", "Bearer "+key)
	request.Header.Set("Content-Type", "application/json")
	response, err := o.client.Do(request)
	if err != nil {
		return nil, errAsk
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errRefused
	}
	limited := io.LimitReader(response.Body, maxAnswer+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, errAsk
	}
	if len(data) > maxAnswer {
		return nil, errTooBig
	}
	var reply struct {
		Answers effort.Answers `json:"answers"`
	}
	if err := json.Unmarshal(data, &reply); err != nil || reply.Answers == nil {
		return nil, errAnswer
	}
	return reply.Answers, nil
}
