package network

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	ssdpAddr       = "239.255.255.250:1900"
	ssdpSearchType = "urn:schemas-upnp-org:service:WANIPConnection:1"
	ssdpTimeout    = 3 * time.Second
)

// SSDP M-SEARCH request.
var ssdpSearchRequest = []byte(strings.Join([]string{
	"M-SEARCH * HTTP/1.1",
	"Host: 239.255.255.250:1900",
	`Man: "ssdp:discover"`,
	"MX: 3",
	"ST: urn:schemas-upnp-org:service:WANIPConnection:1",
	"",
	"",
}, "\r\n"))

// UPnP device description XML structures.
type upnpRoot struct {
	XMLName xml.Name  `xml:"root"`
	Device  upnpDevice `xml:"device"`
}

type upnpDevice struct {
	DeviceType  string       `xml:"deviceType"`
	FriendlyName string      `xml:"friendlyName"`
	ServiceList  upnpServiceList `xml:"serviceList"`
	DeviceList   upnpDeviceList  `xml:"deviceList"`
}

type upnpServiceList struct {
	Service []upnpService `xml:"service"`
}

type upnpDeviceList struct {
	Device []upnpDevice `xml:"device"`
}

type upnpService struct {
	ServiceType string `xml:"serviceType"`
	ControlURL  string `xml:"controlURL"`
}

// UPnPPortMapping attempts to create a UPnP port mapping for the given internal port.
// It returns the external port on success, or an error on failure.
func UPnPPortMapping(internalPort uint16) (externalPort uint16, err error) {
	// 1. Discover IGD via SSDP.
	location, err := discoverIGD()
	if err != nil {
		return 0, fmt.Errorf("SSDP discovery: %w", err)
	}

	// 2. Get device description and find control URL.
	controlURL, err := getControlURL(location)
	if err != nil {
		return 0, fmt.Errorf("getting control URL: %w", err)
	}

	// 3. Determine local IP for the internal client.
	localIP, err := getLocalIPForURL(location)
	if err != nil {
		return 0, fmt.Errorf("determining local IP: %w", err)
	}

	// 4. Send SOAP AddPortMapping request.
	extPort, err := addPortMapping(controlURL, internalPort, localIP)
	if err != nil {
		return 0, fmt.Errorf("AddPortMapping SOAP: %w", err)
	}

	return extPort, nil
}

// discoverIGD sends an SSDP M-SEARCH and returns the LOCATION header from the first response.
func discoverIGD() (string, error) {
	addr, err := net.ResolveUDPAddr("udp", ssdpAddr)
	if err != nil {
		return "", fmt.Errorf("resolving SSDP address: %w", err)
	}

	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return "", fmt.Errorf("dialing SSDP address: %w", err)
	}
	defer conn.Close()

	if err := conn.SetReadDeadline(time.Now().Add(ssdpTimeout)); err != nil {
		return "", fmt.Errorf("setting deadline: %w", err)
	}

	if _, err := conn.Write(ssdpSearchRequest); err != nil {
		return "", fmt.Errorf("sending SSDP M-SEARCH: %w", err)
	}

	buf := make([]byte, 4096)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			return "", fmt.Errorf("reading SSDP response: %w", err)
		}

		location := parseSSDPLocation(buf[:n])
		if location != "" {
			return location, nil
		}
	}
}

// parseSSDPLocation extracts the LOCATION header value from an SSDP response.
func parseSSDPLocation(data []byte) string {
	response := string(data)
	for _, line := range strings.Split(response, "\r\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "LOCATION:") || strings.HasPrefix(line, "Location:") {
			value := strings.TrimPrefix(line, "LOCATION:")
			value = strings.TrimPrefix(value, "Location:")
			return strings.TrimSpace(value)
		}
		// Case-insensitive match.
		upper := strings.ToUpper(line)
		if strings.HasPrefix(upper, "LOCATION:") {
			value := line[9:]
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// getControlURL fetches the device description XML and finds the WANIPConnection control URL.
func getControlURL(location string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, location, nil)
	if err != nil {
		return "", fmt.Errorf("creating request: %w", err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetching device description: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("device description returned status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("reading device description: %w", err)
	}

	var root upnpRoot
	if err := xml.Unmarshal(data, &root); err != nil {
		return "", fmt.Errorf("parsing device description XML: %w", err)
	}

	controlURL := findWANIPControlURL(&root.Device, location)
	if controlURL == "" {
		return "", fmt.Errorf("WANIPConnection service not found in device description")
	}

	return controlURL, nil
}

// findWANIPControlURL recursively searches for the WANIPConnection service control URL.
func findWANIPControlURL(device *upnpDevice, baseURL string) string {
	// Search in this device's service list.
	for _, svc := range device.ServiceList.Service {
		if strings.Contains(svc.ServiceType, "WANIPConnection") && svc.ControlURL != "" {
			return resolveURL(baseURL, svc.ControlURL)
		}
	}

	// Recurse into sub-devices.
	for i := range device.DeviceList.Device {
		if url := findWANIPControlURL(&device.DeviceList.Device[i], baseURL); url != "" {
			return url
		}
	}

	return ""
}

// resolveURL resolves a potentially relative URL against a base URL.
func resolveURL(base, ref string) string {
	if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
		return ref
	}

	// Parse base URL to get scheme + host.
	idx := strings.Index(base, "//")
	if idx == -1 {
		return ref
	}
	pathStart := strings.Index(base[idx+2:], "/")
	if pathStart == -1 {
		return base + ref
	}
	return base[:idx+2+pathStart] + ref
}

// getLocalIPForURL determines the local IP address that would be used to reach the given URL.
func getLocalIPForURL(urlStr string) (net.IP, error) {
	// Extract host from URL.
	host := urlStr
	if idx := strings.Index(host, "//"); idx != -1 {
		host = host[idx+2:]
	}
	if idx := strings.Index(host, "/"); idx != -1 {
		host = host[:idx]
	}
	if idx := strings.LastIndex(host, ":"); idx != -1 {
		host = host[:idx]
	}

	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, "80"), 2*time.Second)
	if err != nil {
		// Fallback: try to get any non-loopback local IP.
		addrs, err := net.InterfaceAddrs()
		if err != nil {
			return nil, fmt.Errorf("getting local IP: %w", err)
		}
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok && !ipNet.IP.IsLoopback() {
				if ipv4 := ipNet.IP.To4(); ipv4 != nil {
					return ipv4, nil
				}
			}
		}
		return nil, fmt.Errorf("no suitable local IP found")
	}
	defer conn.Close()

	localAddr := conn.LocalAddr().(*net.TCPAddr)
	return localAddr.IP.To4(), nil
}

// addPortMapping sends a SOAP AddPortMapping request to the IGD.
func addPortMapping(controlURL string, internalPort uint16, localIP net.IP) (uint16, error) {
	soapBody := fmt.Sprintf(`<?xml version="1.0"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">
  <s:Body>
    <u:AddPortMapping xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1">
      <NewRemoteHost></NewRemoteHost>
      <NewExternalPort>%d</NewExternalPort>
      <NewProtocol>TCP</NewProtocol>
      <NewInternalPort>%d</NewInternalPort>
      <NewInternalClient>%s</NewInternalClient>
      <NewEnabled>1</NewEnabled>
      <NewPortMappingDescription>TogetherTool</NewPortMappingDescription>
      <NewLeaseDuration>7200</NewLeaseDuration>
    </u:AddPortMapping>
  </s:Body>
</s:Envelope>`, internalPort, internalPort, localIP.String())

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, controlURL, bytes.NewReader([]byte(soapBody)))
	if err != nil {
		return 0, fmt.Errorf("creating SOAP request: %w", err)
	}

	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", `"urn:schemas-upnp-org:service:WANIPConnection:1#AddPortMapping"`)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("sending SOAP request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("reading SOAP response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("SOAP AddPortMapping failed with status %d: %s", resp.StatusCode, string(respBody))
	}

	// Check for SOAP fault.
	if bytes.Contains(respBody, []byte("UPnPError")) {
		return 0, fmt.Errorf("SOAP AddPortMapping returned UPnPError: %s", string(respBody))
	}

	return internalPort, nil
}
