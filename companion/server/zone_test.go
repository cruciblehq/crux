package server

import (
	"context"
	"net/netip"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

var testAddr = netip.MustParseAddr("fd00::1")

func testZone() zone {
	return newZone(map[string]netip.Addr{
		"sql.db.internal.": testAddr,
	})
}

func newQuery(t *testing.T, h dnsmessage.Header, questions ...dnsmessage.Question) []byte {
	t.Helper()
	b := dnsmessage.NewBuilder(nil, h)
	if err := b.StartQuestions(); err != nil {
		t.Fatal(err)
	}
	for _, q := range questions {
		if err := b.Question(q); err != nil {
			t.Fatal(err)
		}
	}
	msg, err := b.Finish()
	if err != nil {
		t.Fatal(err)
	}
	return msg
}

func question(name string, typ dnsmessage.Type) dnsmessage.Question {
	return dnsmessage.Question{
		Name:  dnsmessage.MustNewName(name),
		Type:  typ,
		Class: dnsmessage.ClassINET,
	}
}

func ask(t *testing.T, name string, typ dnsmessage.Type) dnsmessage.Message {
	t.Helper()
	query := newQuery(t, dnsmessage.Header{ID: 7, RecursionDesired: true}, question(name, typ))
	return parseResponse(t, testZone().answer(context.Background(), query))
}

func parseResponse(t *testing.T, resp []byte) dnsmessage.Message {
	t.Helper()
	if resp == nil {
		t.Fatal("answer() = nil, want a response")
	}
	var m dnsmessage.Message
	if err := m.Unpack(resp); err != nil {
		t.Fatal(err)
	}
	return m
}

func checkAddress(t *testing.T, m dnsmessage.Message) {
	t.Helper()
	if len(m.Answers) != 1 {
		t.Fatalf("answers = %d, want 1", len(m.Answers))
	}
	aaaa, ok := m.Answers[0].Body.(*dnsmessage.AAAAResource)
	if !ok {
		t.Fatalf("answer = %T, want an AAAA record", m.Answers[0].Body)
	}
	if got := netip.AddrFrom16(aaaa.AAAA); got != testAddr {
		t.Errorf("address = %s, want %s", got, testAddr)
	}
	if m.Answers[0].Header.TTL != nameTTL {
		t.Errorf("TTL = %d, want %d", m.Answers[0].Header.TTL, nameTTL)
	}
}

func TestZoneAnswer_AAAA(t *testing.T) {
	m := ask(t, "sql.db.internal.", dnsmessage.TypeAAAA)
	if m.RCode != dnsmessage.RCodeSuccess {
		t.Fatalf("rcode = %v, want %v", m.RCode, dnsmessage.RCodeSuccess)
	}
	if m.ID != 7 || !m.Response || !m.Authoritative || !m.RecursionDesired || m.RecursionAvailable {
		t.Errorf("header = %+v, want a response to ID 7, with authority and no recursion", m.Header)
	}
	checkAddress(t, m)
}

func TestZoneAnswer_ALL(t *testing.T) {
	checkAddress(t, ask(t, "sql.db.internal.", dnsmessage.TypeALL))
}

func TestZoneAnswer_KeepsCase(t *testing.T) {
	m := ask(t, "SQL.Db.internal.", dnsmessage.TypeAAAA)
	if len(m.Questions) != 1 || m.Questions[0].Name.String() != "SQL.Db.internal." {
		t.Errorf("questions = %v, want SQL.Db.internal.", m.Questions)
	}
	checkAddress(t, m)
}

func TestZoneAnswer_OtherType(t *testing.T) {
	m := ask(t, "sql.db.internal.", dnsmessage.TypeA)
	if m.RCode != dnsmessage.RCodeSuccess || len(m.Answers) != 0 || !m.Authoritative {
		t.Errorf("rcode = %v, answers = %d, want %v with no answers and authority", m.RCode, len(m.Answers), dnsmessage.RCodeSuccess)
	}
}

func TestZoneAnswer_NameAbove(t *testing.T) {
	m := ask(t, "db.internal.", dnsmessage.TypeAAAA)
	if m.RCode != dnsmessage.RCodeSuccess || len(m.Answers) != 0 {
		t.Errorf("rcode = %v, answers = %d, want %v with no answers", m.RCode, len(m.Answers), dnsmessage.RCodeSuccess)
	}
}

func TestZoneAnswer_Missing(t *testing.T) {
	m := ask(t, "web.db.internal.", dnsmessage.TypeAAAA)
	if m.RCode != dnsmessage.RCodeNameError || !m.Authoritative {
		t.Errorf("rcode = %v, authoritative = %v, want %v with authority", m.RCode, m.Authoritative, dnsmessage.RCodeNameError)
	}
}

func TestZoneAnswer_OutsideDomain(t *testing.T) {
	m := ask(t, "example.com.", dnsmessage.TypeAAAA)
	if m.RCode != dnsmessage.RCodeRefused || m.Authoritative {
		t.Errorf("rcode = %v, authoritative = %v, want %v without authority", m.RCode, m.Authoritative, dnsmessage.RCodeRefused)
	}
}

func TestZoneAnswer_OtherClass(t *testing.T) {
	q := question("sql.db.internal.", dnsmessage.TypeAAAA)
	q.Class = dnsmessage.ClassCHAOS
	m := parseResponse(t, testZone().answer(context.Background(), newQuery(t, dnsmessage.Header{}, q)))
	if m.RCode != dnsmessage.RCodeRefused {
		t.Errorf("rcode = %v, want %v", m.RCode, dnsmessage.RCodeRefused)
	}
}

func TestZoneAnswer_TwoQuestions(t *testing.T) {
	q := question("sql.db.internal.", dnsmessage.TypeAAAA)
	m := parseResponse(t, testZone().answer(context.Background(), newQuery(t, dnsmessage.Header{}, q, q)))
	if m.RCode != dnsmessage.RCodeFormatError || len(m.Answers) != 0 {
		t.Errorf("rcode = %v, answers = %d, want %v with no answers", m.RCode, len(m.Answers), dnsmessage.RCodeFormatError)
	}
}

func TestZoneAnswer_NoQuestion(t *testing.T) {
	m := parseResponse(t, testZone().answer(context.Background(), newQuery(t, dnsmessage.Header{})))
	if m.RCode != dnsmessage.RCodeFormatError || len(m.Questions) != 0 {
		t.Errorf("rcode = %v, questions = %d, want %v with no questions", m.RCode, len(m.Questions), dnsmessage.RCodeFormatError)
	}
}

func TestZoneAnswer_OtherOpCode(t *testing.T) {
	q := question("sql.db.internal.", dnsmessage.TypeAAAA)
	m := parseResponse(t, testZone().answer(context.Background(), newQuery(t, dnsmessage.Header{OpCode: 2}, q)))
	if m.RCode != dnsmessage.RCodeNotImplemented {
		t.Errorf("rcode = %v, want %v", m.RCode, dnsmessage.RCodeNotImplemented)
	}
}

func TestZoneAnswer_Response(t *testing.T) {
	q := question("sql.db.internal.", dnsmessage.TypeAAAA)
	if resp := testZone().answer(context.Background(), newQuery(t, dnsmessage.Header{Response: true}, q)); resp != nil {
		t.Errorf("answer() = %v, want nil", resp)
	}
}

func TestZoneAnswer_NotAMessage(t *testing.T) {
	if resp := testZone().answer(context.Background(), []byte{1, 2, 3}); resp != nil {
		t.Errorf("answer() = %v, want nil", resp)
	}
}
