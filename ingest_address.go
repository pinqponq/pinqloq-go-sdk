package pinqloq

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const (
	cloudIngestHost    = "pinqloq-external-api.pinqponq.io"
	cloudIngestAddress = "https://" + cloudIngestHost
)

const portBitSize = 16

var errInvalidIngestAddress = errors.New(
	"pinqloq: IngestAddress must be an http or https address without a path, " +
		"such as https://logs.example.com; the Pinqloq cloud address must use https",
)

func resolveIngestAddress(ingestAddress *string) (string, error) {
	if ingestAddress == nil {
		return cloudIngestAddress, nil
	}

	address, err := url.Parse(*ingestAddress)
	if err != nil {
		// A url.Error repeats the whole address, which can contain a password, so only its cause is kept.
		return "", fmt.Errorf("%w: %w", errInvalidIngestAddress, errors.Unwrap(err))
	}

	if !isHTTPOrHTTPS(address) || !hasOnlySchemeHostAndPort(address) || isCloudWithoutHTTPS(address) {
		return "", errInvalidIngestAddress
	}

	origin := url.URL{Scheme: address.Scheme, Host: address.Host}
	return origin.String(), nil
}

func isHTTPOrHTTPS(address *url.URL) bool {
	return address.Scheme == "http" || address.Scheme == "https"
}

func hasOnlySchemeHostAndPort(address *url.URL) bool {
	hasPath := address.Path != "" && address.Path != "/"
	hasOtherParts := address.User != nil || address.RawQuery != "" || address.Fragment != ""

	return address.Hostname() != "" && isValidPort(address.Port()) && !hasPath && !hasOtherParts
}

func isValidPort(port string) bool {
	if port == "" {
		return true
	}

	_, err := strconv.ParseUint(port, 10, portBitSize)
	return err == nil
}

func isCloudWithoutHTTPS(address *url.URL) bool {
	return strings.EqualFold(address.Hostname(), cloudIngestHost) && address.Scheme != "https"
}
