// File: "eval.go"

package mcpbrowser

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// EvalScript wraps expr in an async IIFE that returns a JSON envelope
// {ok, value} or {ok, error}, so expression exceptions become data instead of
// breaking the session.
func EvalScript(expr string) string {
	return "(async () => { try { const __v = await (" + expr + "); " +
		"return JSON.stringify({ok:true, value: __v === undefined ? null : __v}); " +
		"} catch (e) { return JSON.stringify({ok:false, error: String((e && e.stack) || e)}); } })()"
}

// EvalEnvelope decodes the JSON envelope produced by EvalScript and returns
// the raw JSON value of the expression.
func EvalEnvelope(raw string) (json.RawMessage, error) {
	var env struct {
		OK    bool            `json:"ok"`
		Value json.RawMessage `json:"value"`
		Error string          `json:"error"`
	}
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		return nil, fmt.Errorf("mcpbrowser: decode script envelope: %w", err)
	}
	if !env.OK {
		if env.Error == "" {
			env.Error = "script error"
		}
		return nil, errors.New(env.Error)
	}
	if len(env.Value) == 0 || string(env.Value) == "undefined" {
		return json.RawMessage("null"), nil
	}
	return env.Value, nil
}

const snapshotJS = `(() => {
  const maxElements = 150;
  const maxText = 12000;
  const cssPath = (el) => {
    if (el.id) {
      try {
        const idSel = '#' + CSS.escape(el.id);
        if (document.querySelectorAll(idSel).length === 1) return idSel;
      } catch (e) {}
    }
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1 && node !== document.documentElement) {
      let index = 1;
      let sib = node;
      while ((sib = sib.previousElementSibling)) {
        if (sib.tagName === node.tagName) index++;
      }
      parts.unshift(node.tagName.toLowerCase() + ':nth-of-type(' + index + ')');
      node = node.parentElement;
    }
    return parts.join(' > ');
  };
  const visible = (el) => {
    const r = el.getBoundingClientRect();
    if (r.width <= 0 || r.height <= 0) return false;
    const s = getComputedStyle(el);
    return s.visibility !== 'hidden' && s.display !== 'none';
  };
  const nameOf = (el) => {
    const v = el.getAttribute('aria-label') || el.getAttribute('placeholder') || el.getAttribute('alt') || el.getAttribute('title') || el.innerText || el.value || '';
    return String(v).replace(/\s+/g, ' ').trim().slice(0, 120);
  };
  const roleOf = (el) => {
    const r = el.getAttribute('role');
    if (r) return r;
    const t = el.tagName.toLowerCase();
    if (t === 'a') return 'link';
    if (t === 'button' || t === 'summary') return 'button';
    if (t === 'textarea') return 'textbox';
    if (t === 'select') return 'combobox';
    if (t === 'input') {
      const ty = (el.getAttribute('type') || 'text').toLowerCase();
      if (ty === 'submit' || ty === 'button' || ty === 'reset') return 'button';
      if (ty === 'checkbox') return 'checkbox';
      if (ty === 'radio') return 'radio';
      return 'textbox';
    }
    return t;
  };
  const sel = 'a[href],button,input,textarea,select,summary,[role="button"],[role="link"],[role="textbox"],[role="checkbox"],[role="radio"],[role="menuitem"],[role="tab"],[contenteditable="true"],[onclick]';
  const seen = new Set();
  const elements = [];
  for (const el of document.querySelectorAll(sel)) {
    if (seen.has(el)) continue;
    seen.add(el);
    if (!visible(el)) continue;
    const item = {tag: el.tagName.toLowerCase(), role: roleOf(el), name: nameOf(el), selector: cssPath(el), disabled: !!el.disabled};
    const ty = el.getAttribute('type');
    if (ty) item.type = ty;
    elements.push(item);
    if (elements.length >= maxElements) break;
  }
  let text = '';
  try { text = (document.body && document.body.innerText) ? document.body.innerText : ''; } catch (e) {}
  text = String(text).replace(/\n{3,}/g, '\n\n').trim();
  const truncated = text.length > maxText;
  if (truncated) text = text.slice(0, maxText) + '\n...[truncated]';
  return {title: document.title || '', url: location.href, text: text, elements: elements, truncated: truncated};
})()`

func clickExpr(sel string) string {
	literal, _ := json.Marshal(sel)
	return "(() => { const el = document.querySelector(" + string(literal) + "); " +
		"if (!el) throw new Error('element not found: ' + " + string(literal) + "); " +
		"if (el.disabled) throw new Error('element is disabled: ' + " + string(literal) + "); " +
		"try { el.scrollIntoView({block:'center', inline:'center'}); } catch (e) {} " +
		"if (el.focus) el.focus(); el.click(); return true; })()"
}

func typeExpr(sel, text string, clear, submit bool) string {
	selLit, _ := json.Marshal(sel)
	textLit, _ := json.Marshal(text)
	return `(() => {
  const el = document.querySelector(` + string(selLit) + `);
  if (!el) throw new Error('element not found: ' + ` + string(selLit) + `);
  if (el.disabled) throw new Error('element is disabled: ' + ` + string(selLit) + `);
  const clear = ` + strconv.FormatBool(clear) + `;
  const text = ` + string(textLit) + `;
  if (el.focus) el.focus();
  if (el instanceof HTMLSelectElement) {
    el.value = text;
    el.dispatchEvent(new Event('input', {bubbles:true}));
    el.dispatchEvent(new Event('change', {bubbles:true}));
  } else if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) {
    const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
    const desc = Object.getOwnPropertyDescriptor(proto, 'value');
    const next = (clear ? '' : String(el.value || '')) + text;
    if (desc && desc.set) desc.set.call(el, next); else el.value = next;
    el.dispatchEvent(new Event('input', {bubbles:true}));
    el.dispatchEvent(new Event('change', {bubbles:true}));
  } else if (el.isContentEditable) {
    el.textContent = (clear ? '' : (el.textContent || '')) + text;
    el.dispatchEvent(new InputEvent('input', {bubbles:true, inputType:'insertText', data:text}));
    el.dispatchEvent(new Event('change', {bubbles:true}));
  } else {
    el.textContent = (clear ? '' : (el.textContent || '')) + text;
    el.dispatchEvent(new Event('input', {bubbles:true}));
  }
  if (` + strconv.FormatBool(submit) + `) {
    const form = (el.form || (el.closest && el.closest('form')));
    if (form && typeof form.requestSubmit === 'function') {
      form.requestSubmit();
    } else {
      const opts = {key:'Enter', code:'Enter', keyCode:13, which:13, bubbles:true, cancelable:true};
      el.dispatchEvent(new KeyboardEvent('keydown', opts));
      el.dispatchEvent(new KeyboardEvent('keyup', opts));
    }
  }
  return true;
})()`
}

func waitSelectorExpr(sel string) string {
	literal, _ := json.Marshal(sel)
	return "!!document.querySelector(" + string(literal) + ")"
}

func normalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("url is required")
	}
	if len(raw) > maxURLBytes {
		return "", errors.New("url is too long")
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("url contains control characters")
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https":
		if strings.TrimSpace(u.Host) == "" {
			return "", fmt.Errorf("%s url requires a host", scheme)
		}
	case "file":
		if u.Path == "" {
			return "", errors.New("file url requires a path")
		}
	case "data", "about":
	default:
		return "", fmt.Errorf("unsupported url scheme %q (use http, https, file, data or about)", u.Scheme)
	}
	return raw, nil
}

func formatEvalValue(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return "null"
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return truncateUTF8(s, maxEvalOutputBytes)
	}
	return truncateUTF8(string(raw), maxEvalOutputBytes)
}

func truncateUTF8(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "...[truncated]"
}

func validateWaitMS(ms, max int) error {
	if ms < 0 || ms > max {
		return fmt.Errorf("wait_ms must be between 0 and %d", max)
	}
	return nil
}

// EOF: "eval.go"
