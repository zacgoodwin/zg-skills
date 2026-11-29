package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	capCore      = "urn:ietf:params:jmap:core"
	capMail      = "urn:ietf:params:jmap:mail"
	capCalendars = "urn:plmail:params:jmap:calendars"
)

type jmapAccount struct {
	Name                string                     `json:"name"`
	AccountCapabilities map[string]json.RawMessage `json:"accountCapabilities"`
}

type jmapSession struct {
	APIURL          string                 `json:"apiUrl"`
	Accounts        map[string]jmapAccount `json:"accounts"`
	PrimaryAccounts map[string]string      `json:"primaryAccounts"`
}

// invocation is one JMAP method call or response: [name, arguments, callId].
type invocation struct {
	Name string
	Args json.RawMessage
	ID   string
}

func call(name string, args any, id string) invocation {
	b, _ := json.Marshal(args)
	return invocation{Name: name, Args: b, ID: id}
}

func (i invocation) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{i.Name, i.Args, i.ID})
}

func (i *invocation) UnmarshalJSON(b []byte) error {
	var parts []json.RawMessage
	if err := json.Unmarshal(b, &parts); err != nil {
		return err
	}
	if len(parts) != 3 {
		return fmt.Errorf("jmap: invocation has %d parts, want 3", len(parts))
	}
	if err := json.Unmarshal(parts[0], &i.Name); err != nil {
		return err
	}
	i.Args = parts[1]
	return json.Unmarshal(parts[2], &i.ID)
}

type jmapClient struct {
	base  string
	token string
	http  *http.Client
}

func newJMAPClient(base, token string) *jmapClient {
	return &jmapClient{
		base:  strings.TrimRight(base, "/"),
		token: token,
		http:  &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *jmapClient) do(ctx context.Context, method, u string, body any) ([]byte, int, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	return b, resp.StatusCode, err
}

func problem(b []byte, status int) error {
	var p struct {
		Detail string `json:"detail"`
		Type   string `json:"type"`
	}
	_ = json.Unmarshal(b, &p)
	switch {
	case status == http.StatusUnauthorized:
		if p.Detail == "" {
			p.Detail = "the app password was refused"
		}
		return fmt.Errorf("plMail sign-in failed: %s", p.Detail)
	case p.Detail != "":
		return fmt.Errorf("plMail answered %d: %s", status, p.Detail)
	}
	return fmt.Errorf("plMail answered HTTP %d", status)
}

func (c *jmapClient) session(ctx context.Context) (*jmapSession, error) {
	var lastErr error
	for _, path := range []string{"/.well-known/jmap", "/jmap/session"} {
		b, status, err := c.do(ctx, http.MethodGet, c.base+path, nil)
		if err != nil {
			return nil, err
		}
		if status == http.StatusUnauthorized {
			return nil, problem(b, status)
		}
		if status != http.StatusOK {
			lastErr = problem(b, status)
			continue
		}
		var s jmapSession
		if err := json.Unmarshal(b, &s); err != nil {
			lastErr = fmt.Errorf("plMail session was not JSON; is %s a plMail server?", c.base)
			continue
		}
		if s.APIURL == "" {
			s.APIURL = "/jmap/api"
		}
		baseURL, err := url.Parse(c.base + "/")
		if err != nil {
			return nil, err
		}
		ref, err := url.Parse(s.APIURL)
		if err != nil {
			return nil, err
		}
		s.APIURL = baseURL.ResolveReference(ref).String()
		return &s, nil
	}
	return nil, lastErr
}

// request sends method calls and returns the responses keyed by call id.
// A call that failed is returned as an error from result().
func (c *jmapClient) request(ctx context.Context, apiURL string, using []string, calls []invocation) (jmapResults, error) {
	body := map[string]any{"using": using, "methodCalls": calls}
	b, status, err := c.do(ctx, http.MethodPost, apiURL, body)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, problem(b, status)
	}
	var out struct {
		MethodResponses []invocation `json:"methodResponses"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("plMail response was not JSON: %w", err)
	}
	res := jmapResults{}
	for _, r := range out.MethodResponses {
		res[r.ID] = r
	}
	return res, nil
}

type jmapResults map[string]invocation

// result decodes the response to call id into v.
func (r jmapResults) result(id string, v any) error {
	inv, ok := r[id]
	if !ok {
		return fmt.Errorf("plMail sent no answer for call %s", id)
	}
	if inv.Name == "error" {
		var e struct {
			Type        string `json:"type"`
			Description string `json:"description"`
		}
		_ = json.Unmarshal(inv.Args, &e)
		if e.Description != "" {
			return fmt.Errorf("plMail refused the request (%s): %s", e.Type, e.Description)
		}
		return fmt.Errorf("plMail refused the request (%s)", e.Type)
	}
	return json.Unmarshal(inv.Args, v)
}
