// TailRemote v2.6.2 (AGPL-3.0), web/rtc-stats.js. Only the pure helper
// needed by codec.js is shared by the lab and the authenticated viewer.
export function findSelectedCandidatePair(stats) {
  if (!stats) return null;
  let selectedPairId = null;
  let fallbackPair = null;
  for (const r of stats.values()) {
    if (r.type === 'transport' && r.selectedCandidatePairId) {
      selectedPairId = r.selectedCandidatePairId;
    } else if (r.type === 'candidate-pair' && (r.selected || (!fallbackPair && r.nominated && r.state === 'succeeded'))) {
      fallbackPair = r;
    }
  }
  return (selectedPairId && stats.get?.(selectedPairId)) || fallbackPair;
}
