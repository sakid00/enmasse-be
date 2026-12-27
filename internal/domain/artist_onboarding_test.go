package domain_test

import (
	"testing"

	"github.com/sakid00/enmasse-be/internal/domain"
)

func TestArtistOnboardingComplete(t *testing.T) {
	t.Parallel()
	full := domain.ArtistOnboardingFields{
		FirstName:       "Vote",
		LastName:        "Test 1",
		ArtistName:      "Vote Artist 1",
		Bio:             "Printmaker",
		Nationality:     "Indonesia",
		Address:         "Jl. Onboarding 35",
		Province:        "DKI Jakarta",
		City:            "Jakarta",
		District:        "Menteng",
		WhatsApp:        "+6281234567890",
		InstagramHandle: "votetest01",
		BankName:        "Bank Central",
		Currency:        "IDR",
		BankAddress:     "Jakarta",
		AccountHolder:   "Vote Artist 1",
		AccountNumber:   "1234567890",
		PhotoURL:        "https://media.example/artists/1/profile/a.jpg",
	}
	if !full.Complete() {
		t.Fatal("expected complete onboarding")
	}

	noBio := full
	noBio.Bio = ""
	if noBio.Complete() {
		t.Fatal("bio is required")
	}

	noSocial := full
	noSocial.InstagramHandle = ""
	if noSocial.Complete() {
		t.Fatal("one marketing handle is required")
	}

	webOnly := noSocial
	webOnly.WebsiteURL = "https://artist.example"
	if !webOnly.Complete() {
		t.Fatal("website should count as marketing")
	}

	noBank := full
	noBank.AccountNumber = ""
	if noBank.Complete() {
		t.Fatal("account number is required")
	}

	noPhoto := full
	noPhoto.PhotoURL = ""
	if noPhoto.Complete() {
		t.Fatal("profile photo is required")
	}

	overseas := full
	overseas.Nationality = "Japan"
	if overseas.Complete() {
		t.Fatal("passport is required outside Indonesia")
	}
	overseas.PassportNumber = "JT123456"
	overseas.PassportPhotoURL = "artists/1/passport/a.jpg"
	if !overseas.Complete() {
		t.Fatal("passport number and photo should complete overseas onboarding")
	}
	overseas.WhatsApp = "+819012345678"
	if !overseas.Complete() {
		t.Fatal("international whatsapp should complete overseas onboarding")
	}
}
