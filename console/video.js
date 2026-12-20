import {codecName, sortVideoCodecs} from './codec.js';

export function videoCodec(mimeType) {
  const name = codecName(mimeType ?? '');
  return name === 'HEVC' ? 'H265' : name;
}

// The generated test stream is HEVC Main 8-bit, level 2.1, single RTP stream.
function matchesPattern(codec) {
  const params = new Map((codec.sdpFmtpLine || '').toLowerCase()
    .split(';').map(field => field.trim().split('=')));
  return (params.get('profile-id') ?? '1') === '1' &&
    (params.get('tier-flag') ?? '0') === '0' &&
    (params.get('tx-mode') ?? 'srst') === 'srst' &&
    Number(params.get('max-recv-level-id') ?? params.get('level-id') ?? 93) >= 63;
}

export function videoPreferences(codecs, forceAvc = false) {
  // TailRTC prefers HEVC whenever it is offered. A retry must remove it entirely.
  const offered = codecs.filter(c =>
    videoCodec(c.mimeType) !== 'H265' || (!forceAvc && matchesPattern(c)));
  const hevc = offered.some(c => videoCodec(c.mimeType) === 'H265');
  const avc = offered.some(c => videoCodec(c.mimeType) === 'H264');
  if (!hevc && !avc) throw new Error('Ce navigateur ne propose ni H.265 Main ni H.264 pour WebRTC.');
  const preferred = hevc ? 'H265' : 'H264';
  return {preferred, canRetry: hevc && avc, codecs: sortVideoCodecs(offered, preferred, hevc)};
}
