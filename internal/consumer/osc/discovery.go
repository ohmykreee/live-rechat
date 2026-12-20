package osc

import (
	"context"
	"errors"
	"net"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

const (
	oscQueryServiceType     = "_oscjson._tcp.local."
	mdnsIPv4Group           = "224.0.0.251:5353"
	oscQueryDiscoveryWindow = 800 * time.Millisecond
)

type oscQueryService struct {
	Instance  string
	Port      int
	Addresses []string
}

// discoverOSCQuery is a variable so unit tests do not depend on mDNS traffic
// from the machine running the tests.
var discoverOSCQuery = discoverOSCQueryServices

// discoverOSCQueryServices asks the link-local mDNS group for OSCQuery
// services. VRChat chooses a free TCP port for its OSCQuery HTTP service on
// startup and advertises it as a _oscjson._tcp SRV record, so the advertised
// port is the only reliable way to reach the current instance.
func discoverOSCQueryServices(ctx context.Context) ([]oscQueryService, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	serviceName, err := dnsmessage.NewName(oscQueryServiceType)
	if err != nil {
		return nil, err
	}
	query, err := (&dnsmessage.Message{
		Questions: []dnsmessage.Question{{
			Name:  serviceName,
			Type:  dnsmessage.TypePTR,
			Class: dnsmessage.ClassINET,
		}},
	}).Pack()
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero})
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	destination, err := net.ResolveUDPAddr("udp4", mdnsIPv4Group)
	if err != nil {
		return nil, err
	}
	if _, err := conn.WriteToUDP(query, destination); err != nil {
		return nil, err
	}

	stop := context.AfterFunc(ctx, func() {
		_ = conn.Close()
	})
	defer stop()
	deadline := time.Now().Add(oscQueryDiscoveryWindow)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	records := newOSCQueryRecords()
	buffer := make([]byte, 9000)
	for {
		if err := conn.SetReadDeadline(deadline); err != nil {
			return records.services(), err
		}
		n, _, err := conn.ReadFromUDP(buffer)
		if err != nil {
			if contextErr := ctx.Err(); contextErr != nil {
				return nil, contextErr
			}
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				return records.services(), nil
			}
			return records.services(), err
		}
		var message dnsmessage.Message
		if err := message.Unpack(buffer[:n]); err != nil {
			continue
		}
		records.consume(message)
		if services := records.services(); len(services) > 0 {
			return services, nil
		}
	}
}

type mdnsServerRecord struct {
	target string
	port   int
}

type oscQueryRecords struct {
	instances map[string]struct{}
	servers   map[string]mdnsServerRecord
	addresses map[string][]string
}

func newOSCQueryRecords() *oscQueryRecords {
	return &oscQueryRecords{
		instances: map[string]struct{}{},
		servers:   map[string]mdnsServerRecord{},
		addresses: map[string][]string{},
	}
}

func (r *oscQueryRecords) consume(message dnsmessage.Message) {
	resources := make([]dnsmessage.Resource, 0, len(message.Answers)+len(message.Authorities)+len(message.Additionals))
	resources = append(resources, message.Answers...)
	resources = append(resources, message.Authorities...)
	resources = append(resources, message.Additionals...)
	for _, resource := range resources {
		owner := normalizeMDNSName(resource.Header.Name.String())
		switch body := resource.Body.(type) {
		case *dnsmessage.PTRResource:
			if owner != normalizeMDNSName(oscQueryServiceType) {
				continue
			}
			r.instances[normalizeMDNSName(body.PTR.String())] = struct{}{}
		case *dnsmessage.SRVResource:
			r.servers[owner] = mdnsServerRecord{
				target: normalizeMDNSName(body.Target.String()),
				port:   int(body.Port),
			}
		case *dnsmessage.AResource:
			r.addAddress(owner, net.IP(body.A[:]).String())
		case *dnsmessage.AAAAResource:
			r.addAddress(owner, net.IP(body.AAAA[:]).String())
		}
	}
}

func (r *oscQueryRecords) addAddress(owner, address string) {
	if address == "" || address == "<nil>" {
		return
	}
	for _, existing := range r.addresses[owner] {
		if existing == address {
			return
		}
	}
	r.addresses[owner] = append(r.addresses[owner], address)
}

func (r *oscQueryRecords) services() []oscQueryService {
	services := make([]oscQueryService, 0, len(r.instances))
	for instance := range r.instances {
		// VRChat advertises its OSCQuery endpoint as VRChat-Client-*. Other
		// OSCQuery applications can use the same service type on the LAN.
		if !strings.Contains(instance, "vrchat") {
			continue
		}
		server, ok := r.servers[instance]
		if !ok || server.port < 1 || server.port > 65535 {
			continue
		}
		addresses := append([]string{}, r.addresses[server.target]...)
		sort.Strings(addresses)
		services = append(services, oscQueryService{
			Instance:  instance,
			Port:      server.port,
			Addresses: addresses,
		})
	}
	sort.Slice(services, func(i, j int) bool {
		if services[i].Instance != services[j].Instance {
			return services[i].Instance < services[j].Instance
		}
		return services[i].Port < services[j].Port
	})
	return services
}

func normalizeMDNSName(name string) string {
	return strings.TrimSuffix(strings.ToLower(name), ".")
}
