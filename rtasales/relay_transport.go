package rtasales

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// RelayRequest is a fixed-operation envelope. URLs and HTTP headers are never
// accepted from a browser. Login parameters contain an already digested secret.
type RelayRequest struct {
	Lane   string     `json:"lane"`
	Target string     `json:"target"`
	Params url.Values `json:"params"`
}

const MaximumRelayRequestBytes = 8 << 20

type relayEndpoint struct{ method, address, fields string }

var relayEndpoints = map[string]relayEndpoint{
	"captcha":       {http.MethodGet, "https://mansso.rta-os.com/getVerifyCodeImg", "verifyCodeFlag"},
	"login":         {http.MethodGet, "https://mansso.rta-os.com/doLogin", "redirectURL account password verifyCode verifyCodeFlag"},
	"stores":        {http.MethodGet, "https://manrdprequisition-partner.rta-os.com/appQuery/listStore", ""},
	"productDetail": {http.MethodPost, "https://manrdprequisition-partner.rta-os.com/appQuery/detail", "shopId rfId"},
	"article":       {http.MethodPost, "https://dsa-api-partner.rta-os.com/open/data/query", "showColumns filterParam orderByColumns viewCode pageSize columnSeq pageNum queryParam"},
	"trend":         {http.MethodPost, "https://cockpit-report-gateway.rta-os.com/data/pc/v1/query", "pageCode moduleCode tabCode serviceCode dataCode queryParam filterParam showColumns pageNum pageSize"},
}

// BuildRelayUpstream reconstructs an allowlisted request. Errors deliberately
// omit parameters because a login digest is a replayable credential.
func BuildRelayUpstream(ctx context.Context, envelope RelayRequest) (*http.Request, error) {
	endpoint, ok := relayEndpoints[envelope.Target]
	if !ok {
		return nil, errors.New("unsupported RTA relay operation")
	}
	allowed := make(map[string]bool)
	for _, key := range strings.Fields(endpoint.fields) {
		allowed[key] = true
	}
	for key, values := range envelope.Params {
		if !allowed[key] || len(values) != 1 {
			return nil, errors.New("unsupported RTA relay parameter")
		}
	}
	if envelope.Target == "login" && envelope.Params.Get("redirectURL") != "https://partner.rta-os.com/#index/partner/index" {
		return nil, errors.New("unsupported RTA login callback")
	}
	encoded := envelope.Params.Encode()
	if len(encoded) > MaximumRelayRequestBytes {
		return nil, errors.New("RTA relay parameters exceed size limit")
	}
	address := endpoint.address
	var body io.Reader
	if endpoint.method == http.MethodGet {
		if encoded != "" {
			address += "?" + encoded
		}
	} else {
		body = strings.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, endpoint.method, address, body)
	if err != nil {
		return nil, errors.New("cannot construct RTA relay request")
	}
	setCommonHeaders(request)
	request.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	origin := "https://partner.rta-os.com"
	if envelope.Target == "login" || envelope.Target == "captcha" {
		origin = "https://sso.rta-os.com"
	}
	request.Header.Set("Origin", origin)
	request.Header.Set("Referer", origin+"/")
	switch envelope.Target {
	case "captcha":
		request.Header.Set("Accept", "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8")
		request.Header.Set("Cache-Control", "no-cache")
		request.Header.Set("Pragma", "no-cache")
	case "stores", "trend":
		request.Header.Set("Accept", "application/json")
	case "article":
		request.Header.Set("Accept-Language", "zh-HK,zh;q=0.9,en;q=0.8")
		request.Header.Set("Referer", "https://partner.rta-os.com/index/partner/index")
		request.Header.Set("Sec-Fetch-Dest", "empty")
		request.Header.Set("Sec-Fetch-Mode", "cors")
		request.Header.Set("Sec-Fetch-Site", "same-site")
		request.Header.Set("Sec-GPC", "1")
	}
	if endpoint.method == http.MethodPost {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return request, nil
}

func RelayRedirectAllowed(request *http.Request) bool {
	if request == nil || request.URL == nil || request.URL.User != nil || request.URL.Fragment != "" {
		return false
	}
	for _, endpoint := range relayEndpoints {
		if request.Method == endpoint.method && request.URL.Scheme+"://"+request.URL.Host+request.URL.EscapedPath() == endpoint.address {
			return true
		}
	}
	return false
}
func ValidRelayLane(lane string) bool {
	if len(lane) < 1 || len(lane) > 96 {
		return false
	}
	for _, c := range lane {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

type RelayTransport struct {
	baseURL, lane string
	client        *http.Client
}

func NewRelayTransport(baseURL, laneID string, client *http.Client) (*RelayTransport, error) {
	base, err := url.Parse(baseURL)
	if err != nil || base.Host == "" || (base.Scheme != "https" && base.Scheme != "http") || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return nil, errors.New("invalid relay origin")
	}
	if !ValidRelayLane(laneID) {
		return nil, errors.New("invalid relay lane")
	}
	if client == nil {
		client = http.DefaultClient
	}
	return &RelayTransport{strings.TrimRight(base.String(), "/"), laneID, client}, nil
}
func (t *RelayTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if !RelayRedirectAllowed(request) {
		return nil, errors.New("unsupported RTA relay request")
	}
	target := ""
	for name, endpoint := range relayEndpoints {
		if request.URL.Scheme+"://"+request.URL.Host+request.URL.EscapedPath() == endpoint.address {
			target = name
			break
		}
	}
	params := request.URL.Query()
	if request.Body != nil {
		defer request.Body.Close()
		body, err := io.ReadAll(io.LimitReader(request.Body, MaximumRelayRequestBytes+1))
		if err != nil || len(body) > MaximumRelayRequestBytes {
			return nil, errors.New("cannot read bounded RTA relay parameters")
		}
		params, err = url.ParseQuery(string(body))
		if err != nil {
			return nil, errors.New("invalid RTA relay parameters")
		}
	}
	envelope := RelayRequest{t.lane, target, params}
	if _, err := BuildRelayUpstream(request.Context(), envelope); err != nil {
		return nil, err
	}
	body, err := json.Marshal(envelope)
	if err != nil || len(body) > MaximumRelayRequestBytes {
		return nil, errors.New("RTA relay request exceeds size limit")
	}
	forward, err := http.NewRequestWithContext(request.Context(), http.MethodPost, t.baseURL+"/api/rta/request", bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("cannot construct relay request")
	}
	forward.Header.Set("Content-Type", "application/json")
	response, err := t.client.Do(forward)
	if err != nil {
		if request.Context().Err() != nil {
			return nil, request.Context().Err()
		}
		return nil, errors.New("RTA relay connection failed")
	}
	if code := response.Header.Get("X-RTA-Relay-Error"); code != "" {
		response.Body.Close()
		return nil, fmt.Errorf("RTA relay unavailable (%s)", code)
	}
	response.Request = request
	return response, nil
}
