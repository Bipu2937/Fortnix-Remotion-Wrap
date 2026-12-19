import { getAudioData } from "@remotion/media-utils";

/**
 * Finds beats in a music file with a simple onset detector: short-window
 * energy that jumps well above its recent average. Good enough to cut on the
 * beat of most promo music; no extra dependencies.
 */
export const analyseAudio = async (src: string): Promise<{ beats: number[]; seconds: number }> => {
  const data = await getAudioData(src);
  const ch = data.channelWaveforms[0];
  const rate = data.sampleRate;
  const win = Math.round(rate * 0.023); // about 23 ms
  const energies: number[] = [];
  for (let i = 0; i + win <= ch.length; i += win) {
    let e = 0;
    for (let j = i; j < i + win; j++) e += ch[j] * ch[j];
    energies.push(e / win);
  }
  const beats: number[] = [];
  const hist = 43; // about one second of history
  let last = -1;
  for (let i = hist; i < energies.length; i++) {
    let avg = 0;
    for (let j = i - hist; j < i; j++) avg += energies[j];
    avg /= hist;
    const t = (i * win) / rate;
    if (energies[i] > avg * 1.45 && energies[i] > energies[i - 1] && t - last > 0.28) {
      beats.push(Number(t.toFixed(3)));
      last = t;
    }
  }
  return { beats, seconds: data.durationInSeconds };
};
