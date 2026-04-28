package stt

// PresetOptions returns TranscribeOptions for the given preset name.
// preset must be "fast", "balanced", or "accurate".
func PresetOptions(preset, model, language string, isToggle bool) TranscribeOptions {
	opts := TranscribeOptions{
		Model:                   model,
		Language:                language,
		Task:                    "transcribe",
		ConditionOnPreviousText: false,
		NoSpeechThreshold:       0.6,
	}

	switch preset {
	case "fast":
		opts.VADFilter = isToggle // only VAD for toggle (longer recordings)
		opts.BeamSize = 1
	case "accurate":
		opts.VADFilter = true
		opts.BeamSize = 4
		if isToggle {
			opts.HallucinationSilenceThreshold = 1.5
		}
	default: // "balanced"
		opts.VADFilter = isToggle
		opts.BeamSize = 2
		if isToggle {
			opts.HallucinationSilenceThreshold = 1.5
		}
	}
	return opts
}
