package domain

import "testing"

func TestRenderTextExpandsMappingPlaceholders(t *testing.T) {
	event := Event{
		User: User{Name: "Ada"}, Item: "Rose", Action: "sent", Role: "VIP",
		Content: "hello", Count: 3, Amount: 12.5, Currency: "CNY",
	}
	const template = "{user}|{item}|{action}|{role}|{content}|{count}|{amount}|{currency}"
	const want = "Ada|Rose|sent|VIP|hello|3|12.50|CNY"
	if got := RenderText(template, event); got != want {
		t.Fatalf("rendered placeholders = %q, want %q", got, want)
	}
}

func TestRenderTextNormalizesWhitespaceAndDefaultsViewerName(t *testing.T) {
	const template = "  {user}\n\t{content}  "
	const want = "匿名观众 hello world"
	got := RenderText(template, Event{Content: " hello\n world "})
	if got != want {
		t.Fatalf("rendered whitespace and fallback = %q, want %q", got, want)
	}
}

func TestRenderTextKeepsViewerContentLiteral(t *testing.T) {
	event := Event{
		User: User{Name: "Ada"}, Amount: 2.5, Currency: "USD",
		Content: "How do I use {user} and {amount}?",
	}
	const want = "Ada [USD 2.50]: How do I use {user} and {amount}?"
	if got := RenderText("{user} [{currency} {amount}]: {content}", event); got != want {
		t.Fatalf("rendered paid message = %q, want %q", got, want)
	}
}
