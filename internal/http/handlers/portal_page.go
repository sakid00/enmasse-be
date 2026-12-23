package handlers

import (
	"net/http"
	"net/url"

	"github.com/sakid00/enmasse-be/internal/service"
)

func requestPage(r *http.Request) (service.Page, error) {
	return parsePage(r.URL.Query())
}

func parsePage(q url.Values) (service.Page, error) {
	limit, err := queryLimit(q.Get("limit"))
	if err != nil {
		return service.Page{}, err
	}
	offset, err := queryOffset(q.Get("offset"))
	if err != nil {
		return service.Page{}, err
	}
	return service.Page{Limit: limit, Offset: offset}, nil
}

func optionalRequestPage(r *http.Request) (*service.Page, error) {
	q := r.URL.Query()
	if q.Get("limit") == "" && q.Get("offset") == "" {
		return nil, nil
	}
	page, err := parsePage(q)
	if err != nil {
		return nil, err
	}
	return &page, nil
}
