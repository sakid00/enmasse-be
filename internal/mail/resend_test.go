package mail

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestResendSendOTPUsesTemplate(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer re_test" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("payload json: %v body=%s", err, body)
		}
		if got := payload["from"]; got != "MASSmaker <hello@enmasse.id>" {
			t.Errorf("from = %v", got)
		}
		to, _ := payload["to"].([]any)
		if len(to) != 1 || to[0] != "artist@example.com" {
			t.Errorf("to = %v", payload["to"])
		}
		if _, ok := payload["html"]; ok {
			t.Errorf("html should be omitted: %s", body)
		}
		tmpl, _ := payload["template"].(map[string]any)
		if tmpl["id"] != "tmpl_otp" {
			t.Errorf("template.id = %v", tmpl["id"])
		}
		vars, _ := tmpl["variables"].(map[string]any)
		if vars["code"] != "123456" {
			t.Errorf("code = %v", vars["code"])
		}
		if vars["TTLMinutes"] != float64(10) {
			t.Errorf("TTLMinutes = %v", vars["TTLMinutes"])
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"The enmasse.id domain is not verified."}`))
	}))
	t.Cleanup(srv.Close)

	m := NewResendMailer("re_test", "MASSmaker <hello@enmasse.id>", "tmpl_otp", 10*time.Minute)
	m.endpoint = srv.URL
	err := m.SendOTP(context.Background(), "artist@example.com", "123456")
	if err == nil {
		t.Fatal("expected resend error")
	}
	if !strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "domain is not verified") {
		t.Fatalf("err = %v", err)
	}
}

func TestResendSendClaimUsesText(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("payload json: %v body=%s", err, body)
		}
		if payload["subject"] != "Set your MASSmaker password" {
			t.Errorf("subject = %v", payload["subject"])
		}
		text, _ := payload["text"].(string)
		if !strings.Contains(text, "https://app.example/set-password?token=abc") {
			t.Errorf("text = %v", payload["text"])
		}
		if _, ok := payload["template"]; ok {
			t.Errorf("template should be omitted for claim: %s", body)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"ok"}`))
	}))
	t.Cleanup(srv.Close)

	m := NewResendMailer("re_test", "MASSmaker <hello@enmasse.id>", "tmpl_otp", 10*time.Minute)
	m.endpoint = srv.URL
	if err := m.SendClaim(context.Background(), "artist@example.com", "https://app.example/set-password?token=abc"); err != nil {
		t.Fatal(err)
	}
}

type resendTestPayload struct {
	From     string   `json:"from"`
	To       []string `json:"to"`
	HTML     string   `json:"html"`
	Template *struct {
		ID        string `json:"id"`
		Variables struct {
			ArtistName        string `json:"artistName"`
			FirstName         string `json:"firstName"`
			LastName          string `json:"lastName"`
			PortalURL         string `json:"portalUrl"`
			SelectionDeadline string `json:"selectionDeadline"`
		} `json:"variables"`
	} `json:"template"`
}

func TestResendSendShortlistedUsesTemplate(t *testing.T) {
	t.Parallel()
	m := resendMailerFor(t, func(t *testing.T, payload resendTestPayload) {
		t.Helper()
		assertResendTo(t, payload, "artist@example.com")
		assertResendTemplateID(t, payload, shortlistedTemplateID)
		if payload.Template != nil && payload.Template.Variables.ArtistName != "Ayu Draws" {
			t.Errorf("artistName = %v", payload.Template.Variables.ArtistName)
		}
	})
	if err := m.SendShortlisted(context.Background(), "artist@example.com", "Ayu Draws"); err != nil {
		t.Fatal(err)
	}
}

func TestResendSendExternalCuratorInviteUsesTemplate(t *testing.T) {
	t.Parallel()
	m := resendMailerFor(t, func(t *testing.T, payload resendTestPayload) {
		t.Helper()
		assertResendTo(t, payload, "curator@example.com")
		assertResendTemplateID(t, payload, externalCuratorInviteTemplateID)
		if payload.Template == nil {
			return
		}
		vars := payload.Template.Variables
		if vars.FirstName != "Ada" || vars.LastName != "Lovelace" {
			t.Errorf("name = %s %s", vars.FirstName, vars.LastName)
		}
		if vars.PortalURL != "http://localhost:8000" {
			t.Errorf("portalUrl = %v", vars.PortalURL)
		}
		if vars.SelectionDeadline != "31 December 2026, 23:59 WIB" {
			t.Errorf("selectionDeadline = %v", vars.SelectionDeadline)
		}
	})
	err := m.SendExternalCuratorInvite(
		context.Background(),
		"curator@example.com",
		"Ada",
		"Lovelace",
		"http://localhost:8000",
		"31 December 2026, 23:59 WIB",
	)
	if err != nil {
		t.Fatal(err)
	}
}

func resendMailerFor(t *testing.T, check func(*testing.T, resendTestPayload)) *ResendMailer {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload resendTestPayload
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Errorf("payload json: %v body=%s", err, body)
		}
		check(t, payload)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"ok"}`))
	}))
	t.Cleanup(srv.Close)
	m := NewResendMailer("re_test", "MASSmaker <hello@enmasse.id>", "tmpl_otp", 10*time.Minute)
	m.endpoint = srv.URL
	return m
}

func assertResendTo(t *testing.T, payload resendTestPayload, want string) {
	t.Helper()
	if payload.From != "MASSmaker <hello@enmasse.id>" {
		t.Errorf("from = %v", payload.From)
	}
	if len(payload.To) != 1 || payload.To[0] != want {
		t.Errorf("to = %v", payload.To)
	}
	if payload.HTML != "" {
		t.Errorf("html should be omitted")
	}
}

func assertResendTemplateID(t *testing.T, payload resendTestPayload, want string) {
	t.Helper()
	if payload.Template == nil || payload.Template.ID != want {
		t.Errorf("template = %+v", payload.Template)
	}
}
