package domain

import "strings"

type ArtistOnboardingFields struct {
	FirstName        string
	LastName         string
	ArtistName       string
	Bio              string
	Nationality      string
	Address          string
	Province         string
	City             string
	District         string
	WhatsApp         string
	InstagramHandle  string
	TwitterHandle    string
	WebsiteURL       string
	BankName         string
	Currency         string
	BankAddress      string
	AccountHolder    string
	AccountNumber    string
	PhotoURL         string
	PassportNumber   string
	PassportPhotoURL string
}

func (f ArtistOnboardingFields) Complete() bool {
	return f.personalComplete() && f.marketingComplete() && f.bankingComplete()
}

func (f ArtistOnboardingFields) personalComplete() bool {
	return filledAll(
		f.FirstName,
		f.LastName,
		f.ArtistName,
		f.Bio,
		f.Nationality,
		f.Address,
		f.Province,
		f.City,
		f.District,
	) && ValidArtistWhatsApp(f.WhatsApp) && filled(f.PhotoURL) && f.passportComplete()
}

func (f ArtistOnboardingFields) passportComplete() bool {
	if !needsPassport(f.Nationality) {
		return true
	}
	return filled(f.PassportNumber) && filled(f.PassportPhotoURL)
}

func needsPassport(nationality string) bool {
	trimmed := strings.TrimSpace(nationality)
	return trimmed != "" && !strings.EqualFold(trimmed, "Indonesia")
}

func (f ArtistOnboardingFields) marketingComplete() bool {
	return filled(f.InstagramHandle) || filled(f.TwitterHandle) || filled(f.WebsiteURL)
}

func (f ArtistOnboardingFields) bankingComplete() bool {
	return filledAll(
		f.BankName,
		f.Currency,
		f.BankAddress,
		f.AccountHolder,
		f.AccountNumber,
	)
}

func filled(value string) bool {
	return strings.TrimSpace(value) != ""
}

func filledAll(values ...string) bool {
	for _, value := range values {
		if !filled(value) {
			return false
		}
	}
	return true
}
