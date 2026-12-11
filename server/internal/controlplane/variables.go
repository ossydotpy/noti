package controlplane

func MergeTemplateVariables(defaults map[string]any, overrides map[string]any) map[string]any {
	merged := cloneVariableMap(defaults)
	for key, override := range overrides {
		if nested, ok := override.(map[string]any); ok {
			if existing, ok := merged[key].(map[string]any); ok {
				merged[key] = MergeTemplateVariables(existing, nested)
				continue
			}
		}
		merged[key] = cloneVariableValue(override)
	}
	return merged
}

func cloneVariableMap(source map[string]any) map[string]any {
	cloned := make(map[string]any, len(source))
	for key, value := range source {
		cloned[key] = cloneVariableValue(value)
	}
	return cloned
}

func cloneVariableValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return cloneVariableMap(typed)
	case []any:
		cloned := make([]any, len(typed))
		for index, item := range typed {
			cloned[index] = cloneVariableValue(item)
		}
		return cloned
	default:
		return value
	}
}
