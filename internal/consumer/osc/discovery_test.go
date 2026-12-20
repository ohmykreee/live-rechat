package osc

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

func mdnsName(t *testing.T, value string) dnsmessage.Name {
	t.Helper()
	name, err := dnsmessage.NewName(value)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

func mdnsResource(name string, body dnsmessage.ResourceBody) dnsmessage.Resource {
	return dnsmessage.Resource{
		Header: dnsmessage.ResourceHeader{
			Name:  dnsmessage.MustNewName(name),
			Class: dnsmessage.ClassINET,
		},
		Body: body,
	}
}

func TestOSCQueryRecordsCollectAdvertisedServices(t *testing.T) {
	records := newOSCQueryRecords()
	instance := "VRChat-Client-Test._oscjson._tcp.local."
	target := "VRChat-Client-Test.oscjson.local."

	// PTR answers can arrive in one packet while the SRV and address records
	// arrive in additional records or a later packet.
	records.consume(dnsmessage.Message{
		Answers: []dnsmessage.Resource{
			mdnsResource("_oscjson._tcp.local.", &dnsmessage.PTRResource{PTR: mdnsName(t, instance)}),
			mdnsResource("_other._tcp.local.", &dnsmessage.PTRResource{PTR: mdnsName(t, "VRChat-Client-NotOurs._other._tcp.local.")}),
			mdnsResource("_oscjson._tcp.local.", &dnsmessage.PTRResource{PTR: mdnsName(t, "OtherApp._oscjson._tcp.local.")}),
		},
	})
	if services := records.services(); len(services) != 0 {
		t.Fatalf("services before SRV records = %v, want none", services)
	}

	records.consume(dnsmessage.Message{
		Additionals: []dnsmessage.Resource{
			mdnsResource(instance, &dnsmessage.SRVResource{Port: 52173, Target: mdnsName(t, target)}),
			mdnsResource(target, &dnsmessage.AResource{A: [4]byte{127, 0, 0, 1}}),
			mdnsResource(target, &dnsmessage.AAAAResource{AAAA: [16]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}}),
			mdnsResource(target, &dnsmessage.AResource{A: [4]byte{127, 0, 0, 1}}),
		},
	})
	services := records.services()
	if len(services) != 1 {
		t.Fatalf("services = %v, want one VRChat service", services)
	}
	got := services[0]
	if got.Instance != "vrchat-client-test._oscjson._tcp.local" || got.Port != 52173 {
		t.Fatalf("unexpected service %+v", got)
	}
	if len(got.Addresses) != 2 || got.Addresses[0] != "127.0.0.1" || got.Addresses[1] != "::1" {
		t.Fatalf("unexpected service addresses %v", got.Addresses)
	}
}

func TestOSCQueryRecordsSortAndIgnoreInvalidServices(t *testing.T) {
	records := newOSCQueryRecords()
	records.consume(dnsmessage.Message{
		Answers: []dnsmessage.Resource{
			mdnsResource("_oscjson._tcp.local.", &dnsmessage.PTRResource{PTR: mdnsName(t, "vrchat-client-z._oscjson._tcp.local.")}),
			mdnsResource("_oscjson._tcp.local.", &dnsmessage.PTRResource{PTR: mdnsName(t, "vrchat-client-a._oscjson._tcp.local.")}),
			mdnsResource("_oscjson._tcp.local.", &dnsmessage.PTRResource{PTR: mdnsName(t, "vrchat-client-bad._oscjson._tcp.local.")}),
		},
		Additionals: []dnsmessage.Resource{
			mdnsResource("vrchat-client-z._oscjson._tcp.local.", &dnsmessage.SRVResource{Port: 52173, Target: mdnsName(t, "z.local.")}),
			mdnsResource("vrchat-client-a._oscjson._tcp.local.", &dnsmessage.SRVResource{Port: 52200, Target: mdnsName(t, "a.local.")}),
			mdnsResource("vrchat-client-bad._oscjson._tcp.local.", &dnsmessage.SRVResource{Port: 0, Target: mdnsName(t, "bad.local.")}),
		},
	})
	services := records.services()
	if len(services) != 2 || services[0].Instance != "vrchat-client-a._oscjson._tcp.local" ||
		services[1].Instance != "vrchat-client-z._oscjson._tcp.local" {
		t.Fatalf("unexpected sorted services %v", services)
	}
}

func TestDiscoverOSCQueryServicesHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	services, err := discoverOSCQueryServices(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("discoverOSCQueryServices() error = %v, want context canceled", err)
	}
	if len(services) != 0 {
		t.Fatalf("discoverOSCQueryServices() returned %v for a canceled context", services)
	}
}
