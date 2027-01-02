package service

import "strings"

func intakeNameQuery(q string) string {
	return strings.ToLower(strings.TrimSpace(q))
}

func containsFold(value, q string) bool {
	return strings.Contains(strings.ToLower(value), q)
}

func legalFullName(firstName, lastName string) string {
	return strings.TrimSpace(firstName + " " + lastName)
}

func personNameMatch(q, artistName, firstName, lastName string) bool {
	q = intakeNameQuery(q)
	if q == "" {
		return true
	}
	return containsFold(artistName, q) ||
		containsFold(firstName, q) ||
		containsFold(lastName, q) ||
		containsFold(legalFullName(firstName, lastName), q)
}

func openCallNameMatch(item OpenCallApplicationView, q string) bool {
	return personNameMatch(q, item.ArtistName, item.FirstName, item.LastName)
}

func registeredArtistNameMatch(item RegisteredArtistView, q string) bool {
	if personNameMatch(q, item.ArtistName, item.FirstName, item.LastName) {
		return true
	}
	q = intakeNameQuery(q)
	return q != "" && containsFold(item.Email, q)
}

func filterOpenCallNames(items []OpenCallApplicationView, q string) []OpenCallApplicationView {
	return filterIntakeNames(items, q, openCallNameMatch)
}

func filterRegisteredNames(items []RegisteredArtistView, q string) []RegisteredArtistView {
	return filterIntakeNames(items, q, registeredArtistNameMatch)
}

func filterIntakeNames[T any](items []T, q string, match func(T, string) bool) []T {
	if intakeNameQuery(q) == "" {
		return items
	}
	out := make([]T, 0, len(items))
	for _, item := range items {
		if match(item, q) {
			out = append(out, item)
		}
	}
	return out
}
