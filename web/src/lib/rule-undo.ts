import type {
  AppConfig,
  LocalUndo,
  RuleScope,
  VTSParameter,
  WebRule,
} from "./types";
import { VTS_MAX_PARAMETERS } from "./vts";

// Rule edits live only in the console configuration until the user saves. The
// helpers below therefore take a snapshot or a set of IDs and change the
// current config in place; no API request is involved.

function rulesFor(config: AppConfig, scope: RuleScope): WebRule[] {
  if (scope === "osc") return config.consumers.osc.rules;
  if (scope === "vts") return config.consumers.vts.rules;
  if (scope === "highlight") return config.consumers.web.highlight.rules;
  if (scope === "dglab") return config.consumers.dglab.rules;
  return config.consumers.webhook.rules;
}

function setRules(config: AppConfig, scope: RuleScope, rules: WebRule[]): void {
  if (scope === "osc") {
    config.consumers.osc.rules =
      rules as AppConfig["consumers"]["osc"]["rules"];
  } else if (scope === "vts") {
    config.consumers.vts.rules =
      rules as AppConfig["consumers"]["vts"]["rules"];
  } else if (scope === "highlight") {
    config.consumers.web.highlight.rules =
      rules as AppConfig["consumers"]["web"]["highlight"]["rules"];
  } else if (scope === "dglab") {
    config.consumers.dglab.rules =
      rules as AppConfig["consumers"]["dglab"]["rules"];
  } else {
    config.consumers.webhook.rules =
      rules as AppConfig["consumers"]["webhook"]["rules"];
  }
}

// takeRuleForUndo removes a rule and returns the action that puts it back.
// The rule is copied so the toast does not keep a reactive proxy.
export function takeRuleForUndo(
  config: AppConfig,
  scope: RuleScope,
  id: string,
): LocalUndo | null {
  const rules = rulesFor(config, scope);
  const index = rules.findIndex((rule) => rule.id === id);
  if (index < 0) return null;
  const rule = JSON.parse(JSON.stringify(rules[index])) as WebRule;
  const previousId = index > 0 ? rules[index - 1].id : "";
  const nextId = index + 1 < rules.length ? rules[index + 1].id : "";
  setRules(
    config,
    scope,
    rules.filter((rule) => rule.id !== id),
  );
  return { kind: "restore-rule", scope, index, previousId, nextId, rule };
}

// takeVTSParameterForUndo removes a custom parameter and returns the action
// that puts it back. Custom parameters are identified by name, so the undo
// snapshot keeps the surrounding names to recover the original order.
export function takeVTSParameterForUndo(
  config: AppConfig,
  index: number,
): LocalUndo | null {
  const parameters = config.consumers.vts.parameters;
  const current = parameters[index];
  if (!current) return null;
  const parameter = JSON.parse(JSON.stringify(current)) as VTSParameter;
  const previousName = index > 0 ? parameters[index - 1].name : "";
  const nextName =
    index + 1 < parameters.length ? parameters[index + 1].name : "";
  config.consumers.vts.parameters = parameters.filter((_, i) => i !== index);
  return {
    kind: "restore-vts-parameter",
    index,
    previousName,
    nextName,
    parameter,
  };
}

// applyLocalUndo is intentionally idempotent: restoring a rule that is already
// present, restoring a parameter that is already present, or removing rules
// that are already gone, does nothing. It returns false when a parameter
// cannot be restored because the official per-plugin limit is already full.
export function applyLocalUndo(config: AppConfig, action: LocalUndo): boolean {
  if (action.kind === "restore-vts-parameter") {
    const parameters = config.consumers.vts.parameters;
    const name = action.parameter.name.toLocaleLowerCase();
    if (
      parameters.some(
        (parameter) => parameter.name.toLocaleLowerCase() === name,
      )
    )
      return true;
    if (parameters.length >= VTS_MAX_PARAMETERS) return false;
    // Prefer the original neighbours so deleting several parameters and
    // undoing them in a different order still restores the original order.
    const previous = action.previousName
      ? parameters.findIndex(
          (parameter) => parameter.name === action.previousName,
        )
      : -1;
    const next = action.nextName
      ? parameters.findIndex((parameter) => parameter.name === action.nextName)
      : -1;
    let index = Math.min(Math.max(action.index, 0), parameters.length);
    if (previous >= 0) index = previous + 1;
    else if (next >= 0) index = next;
    config.consumers.vts.parameters = [
      ...parameters.slice(0, index),
      action.parameter,
      ...parameters.slice(index),
    ];
    return true;
  }
  const rules = rulesFor(config, action.scope);
  if (action.kind === "restore-rule") {
    if (rules.some((rule) => rule.id === action.rule.id)) return true;
    // Prefer the original neighbours so deleting several rules and undoing
    // them in a different order still restores the original priority.
    const previous = action.previousId
      ? rules.findIndex((rule) => rule.id === action.previousId)
      : -1;
    const next = action.nextId
      ? rules.findIndex((rule) => rule.id === action.nextId)
      : -1;
    let index = Math.min(Math.max(action.index, 0), rules.length);
    if (previous >= 0) index = previous + 1;
    else if (next >= 0) index = next;
    setRules(config, action.scope, [
      ...rules.slice(0, index),
      action.rule,
      ...rules.slice(index),
    ]);
    return true;
  }
  const ids = new Set(action.ids);
  setRules(
    config,
    action.scope,
    rules.filter((rule) => !ids.has(rule.id)),
  );
  return true;
}
