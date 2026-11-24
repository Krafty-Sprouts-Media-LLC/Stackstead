// The five states the old screens' queries name (ok, warn, err, idle, run).
// v6 draws them with its own dot, where idle is "off" (routes/apps/part/tone.tsx).
export type Tone = 'ok' | 'warn' | 'err' | 'idle' | 'run'
