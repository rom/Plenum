import { describe, expect, it } from 'vitest';
import {
  acceptableVideo,
  DRIFT_LIMIT,
  embedCommand,
  embedOrigin,
  embedURL,
  expectedPosition,
  formatMB,
  formatTime,
  mediaProblems,
  needsSeek,
  parseVideoURL,
  providerName,
  sliderPercent,
  sliderStart,
  sliderTolerance,
  validVideo,
  videoAllowed,
} from '../src/lib/media';
import { convertSlide, newSlide } from '../src/lib/slides';
import { sampleResults } from '../src/lib/sample';
import type { Slide, VideoInfo } from '../src/lib/types';

const t = (k: string) => k;
const pic = (id: string, extra: object = {}) => ({ id, label: '', image: '/media/' + id, alt: 'A ' + id, ...extra });
const info: VideoInfo = { upload: true, max_bytes: 50 << 20, caption_max_bytes: 512 << 10, embeds: { youtube: true, vimeo: false, peertube: ['tube.example.org'] } };

describe('mediaProblems', () => {
  it('TestMediaProblems_LogicValidImageChoice', () => {
    const s: Slide = { ...newSlide('image_choice', t), options: [pic('a'), pic('b')] };
    expect(mediaProblems(s)).toEqual([]);
  });
  it('TestMediaProblems_BoundaryImageCount', () => {
    const one: Slide = { ...newSlide('image_choice', t), options: [pic('a')] };
    expect(mediaProblems(one)).toEqual(['editor.problem.options']);
    const many: Slide = { ...newSlide('image_choice', t), options: Array.from({ length: 13 }, (_, i) => pic('p' + i)) };
    expect(mediaProblems(many)).toEqual(['editor.problem.tooManyImages']);
    const twelve: Slide = { ...many, options: many.options!.slice(0, 12) };
    expect(mediaProblems(twelve)).toEqual([]);
  });
  it('TestMediaProblems_WhitespaceAltIsMissing', () => {
    const s: Slide = { ...newSlide('image_choice', t), options: [pic('a', { alt: '  ' }), pic('b', { image: '' })] };
    expect(mediaProblems(s)).toEqual(['editor.problem.optionImage', 'editor.problem.optionAlt']);
    expect(mediaProblems({ ...s, options: undefined })).toContain('editor.problem.options');
  });
  it('TestMediaProblems_BoundarySlider', () => {
    const s = newSlide('slider', t);
    expect(mediaProblems(s)).toEqual([]);
    expect(mediaProblems({ ...s, correct_value: 0, tolerance: 100 })).toEqual([]);
    expect(mediaProblems({ ...s, correct_value: 101 })).toEqual(['editor.problem.correctValue']);
    expect(mediaProblems({ ...s, tolerance: -1 })).toEqual(['editor.problem.tolerance']);
    expect(mediaProblems({ ...s, tolerance: 100.5 })).toEqual(['editor.problem.tolerance']);
    expect(mediaProblems({ ...s, min_value: 10, max_value: 10 })).toEqual(['editor.problem.range']);
    expect(mediaProblems({ ...s, step: 0 })).toEqual(['editor.problem.range']);
    expect(mediaProblems({ ...s, step: 200 })).toEqual(['editor.problem.range']);
    expect(mediaProblems({ ...s, min_value: undefined, max_value: undefined, step: undefined })).toEqual([]);
  });
  it('TestMediaProblems_MalformedVideo', () => {
    const s = newSlide('content', t);
    expect(mediaProblems({ ...s, video: { kind: 'file', src: '/media/abc' } })).toEqual([]);
    expect(mediaProblems({ ...s, video: { kind: 'file', src: '' } })).toEqual(['editor.problem.video']);
    expect(mediaProblems({ ...s, video: { kind: 'file', src: '/media/abc', captions: '/media/c', captions_lang: 'sv-SE' } })).toEqual([]);
    expect(mediaProblems({ ...s, video: { kind: 'file', src: '/media/abc', captions: '/media/c', captions_lang: 'Swedish' } })).toEqual(['editor.problem.captionsLang']);
  });
});

describe('slider helpers', () => {
  it('TestSliderTolerance_LogicDefaultShare', () => {
    expect(sliderTolerance({ min_value: 0, max_value: 100 })).toBe(5);
    expect(sliderTolerance({ min_value: -1, max_value: 1 })).toBe(0.1);
    expect(sliderTolerance({})).toBe(5);
    expect(sliderTolerance({ tolerance: 0, min_value: 0, max_value: 100 })).toBe(0);
  });
  it('TestSliderPercent_BoundaryClamp', () => {
    expect(sliderPercent(50, 0, 100)).toBe(50);
    expect(sliderPercent(-5, 0, 100)).toBe(0);
    expect(sliderPercent(500, 0, 100)).toBe(100);
    expect(sliderPercent(1, 1, 1)).toBe(0);
    expect(sliderPercent(NaN, 0, 1)).toBe(0);
  });
  it('TestSliderStart_LogicSnapsToStep', () => {
    expect(sliderStart(0, 100, 1)).toBe(50);
    expect(sliderStart(0, 10, 3)).toBe(6);
    expect(sliderStart(0, 1, 0.1)).toBe(0.5);
    expect(sliderStart(0, 10, 0)).toBe(5);
    expect(sliderStart(0, 1, 5)).toBe(0);
  });
});

describe('video addresses', () => {
  it('TestParseVideoURL_LogicProviders', () => {
    expect(parseVideoURL('https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=10')).toEqual({ kind: 'youtube', src: 'dQw4w9WgXcQ' });
    expect(parseVideoURL('https://youtu.be/dQw4w9WgXcQ')).toEqual({ kind: 'youtube', src: 'dQw4w9WgXcQ' });
    expect(parseVideoURL('https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ')).toEqual({ kind: 'youtube', src: 'dQw4w9WgXcQ' });
    expect(parseVideoURL('https://m.youtube.com/shorts/dQw4w9WgXcQ')).toEqual({ kind: 'youtube', src: 'dQw4w9WgXcQ' });
    expect(parseVideoURL('https://vimeo.com/76979871')).toEqual({ kind: 'vimeo', src: '76979871' });
    expect(parseVideoURL('https://player.vimeo.com/video/76979871')).toEqual({ kind: 'vimeo', src: '76979871' });
    expect(parseVideoURL('https://Tube.Example.org/w/9c9de5e8-0a1e-484a-b099-e80766180a6d')).toEqual({ kind: 'peertube', host: 'tube.example.org', src: '9c9de5e8-0a1e-484a-b099-e80766180a6d' });
    expect(parseVideoURL('https://tube.example.org/videos/watch/abcdefgh')).toEqual({ kind: 'peertube', host: 'tube.example.org', src: 'abcdefgh' });
    expect(parseVideoURL(' /media/abc123 ')).toEqual({ kind: 'file', src: '/media/abc123' });
  });
  it('TestParseVideoURL_MalformedAndSecurity', () => {
    for (const bad of [
      '',
      'not a url',
      'javascript:alert(1)',
      'ftp://youtube.com/watch?v=dQw4w9WgXcQ',
      'https://user:pw@youtube.com/watch?v=dQw4w9WgXcQ',
      'https://youtube.com/watch?v=short',
      'https://youtube.com/embed/dQw4w9WgXcQ/extra',
      'https://vimeo.com/channels/staff',
      'https://tube.example.org:8443/w/abcdefgh',
      'https://tube.example.org/w/abc',
      'https://10.0.0.1/w/abcdefgh',
      'https://example.org/some/page',
      '/media/../etc/passwd',
    ]) {
      expect(parseVideoURL(bad), bad).toBeNull();
    }
  });
  it('TestValidVideo_UnexpectedKind', () => {
    expect(validVideo({ kind: 'flash' as never, src: 'x' })).toBe(false);
    expect(validVideo({ kind: 'peertube', src: 'abcdefgh' })).toBe(false);
  });
  it('TestVideoAllowed_SecurityOptIn', () => {
    expect(videoAllowed({ kind: 'file', src: '/media/a' }, undefined)).toBe(true);
    expect(videoAllowed({ kind: 'youtube', src: 'dQw4w9WgXcQ' }, undefined)).toBe(false);
    expect(videoAllowed({ kind: 'youtube', src: 'dQw4w9WgXcQ' }, info)).toBe(true);
    expect(videoAllowed({ kind: 'vimeo', src: '1' }, info)).toBe(false);
    expect(videoAllowed({ kind: 'peertube', host: 'tube.example.org', src: 'abcdefgh' }, info)).toBe(true);
    expect(videoAllowed({ kind: 'peertube', host: 'evil.example.com', src: 'abcdefgh' }, info)).toBe(false);
    expect(videoAllowed({ kind: 'peertube', src: 'abcdefgh' }, info)).toBe(false);
  });
  it('TestEmbedURL_SecurityPrivacyPlayers', () => {
    const yt = embedURL({ kind: 'youtube', src: 'dQw4w9WgXcQ' }, 'https://plenum.example.org', true);
    expect(yt.startsWith('https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?')).toBe(true);
    expect(yt).toContain('enablejsapi=1');
    expect(yt).toContain('origin=https%3A%2F%2Fplenum.example.org');
    expect(yt).not.toContain('autoplay');
    expect(embedURL({ kind: 'youtube', src: 'dQw4w9WgXcQ' }, 'x')).not.toContain('enablejsapi');
    expect(embedURL({ kind: 'vimeo', src: '123' }, 'x')).toBe('https://player.vimeo.com/video/123?dnt=1&playsinline=1');
    expect(embedURL({ kind: 'peertube', host: 'tube.example.org', src: 'abcdefgh' }, 'x', true)).toBe('https://tube.example.org/videos/embed/abcdefgh?api=1&p2p=0&warningTitle=0&peertubeLink=0');
    expect(embedURL({ kind: 'peertube', host: 'tube.example.org', src: 'abcdefgh' }, 'x')).not.toContain('api=1');
    expect(embedURL({ kind: 'file', src: '/media/a' }, 'x')).toBe('');
  });
  it('TestEmbedURL_EncodingId', () => {
    expect(embedURL({ kind: 'vimeo', src: '1?a=b' }, 'x')).toContain('/video/1%3Fa%3Db?');
  });
  it('TestEmbedOrigin_LogicPerProvider', () => {
    expect(embedOrigin({ kind: 'youtube', src: '' })).toBe('https://www.youtube-nocookie.com');
    expect(embedOrigin({ kind: 'vimeo', src: '' })).toBe('https://player.vimeo.com');
    expect(embedOrigin({ kind: 'peertube', host: 'tube.example.org', src: '' })).toBe('https://tube.example.org');
    expect(embedOrigin({ kind: 'file', src: '' })).toBe('');
    expect(providerName({ kind: 'peertube', host: 'tube.example.org', src: '' })).toBe('PeerTube (tube.example.org)');
    expect(providerName({ kind: 'youtube', src: '' })).toBe('YouTube');
    expect(providerName({ kind: 'file', src: '' })).toBe('');
  });
  it('TestEmbedCommand_LogicProtocols', () => {
    expect(JSON.parse(embedCommand('youtube', 'play'))).toEqual({ event: 'command', func: 'playVideo', args: [] });
    expect(JSON.parse(embedCommand('youtube', 'seek', 12.5))).toEqual({ event: 'command', func: 'seekTo', args: [12.5, true] });
    expect(JSON.parse(embedCommand('vimeo', 'pause'))).toEqual({ method: 'pause' });
    expect(JSON.parse(embedCommand('vimeo', 'seek', 3))).toEqual({ method: 'setCurrentTime', value: 3 });
    expect(JSON.parse(embedCommand('peertube', 'seek', 4, 7))).toEqual({ id: 7, method: 'peertube::seek', params: 4 });
    expect(JSON.parse(embedCommand('peertube', 'play'))).toEqual({ id: 1, method: 'peertube::play' });
    expect(embedCommand('file', 'play')).toBe('');
  });
});

describe('big screen sync', () => {
  it('TestExpectedPosition_LogicClock', () => {
    expect(expectedPosition({ playing: false, position: 12, seq: 0 }, 1000, 99999, 0)).toBe(12);
    // Frame made at server time 1000 at position 10; now is local 4000 with
    // the server 1000 ms ahead → 4 s later on the server.
    expect(expectedPosition({ playing: true, position: 10, seq: 0 }, 1000, 4000, 1000)).toBe(14);
    expect(expectedPosition({ playing: false, position: -3, seq: 0 }, 0, 0, 0)).toBe(0);
    expect(expectedPosition({ playing: true, position: 0, seq: 0 }, 5000, 0, 0)).toBe(0);
  });
  it('TestNeedsSeek_BoundaryDrift', () => {
    expect(needsSeek(10, 10 + DRIFT_LIMIT, false)).toBe(false);
    expect(needsSeek(10, 10 + DRIFT_LIMIT + 0.01, false)).toBe(true);
    expect(needsSeek(10, 10, true)).toBe(true);
    // Past the end of the video the target is the end.
    expect(needsSeek(60, 500, false, 60)).toBe(false);
    expect(needsSeek(10, 500, false, NaN)).toBe(true);
  });
  it('TestFormatTime_Boundary', () => {
    expect(formatTime(0)).toBe('0:00');
    expect(formatTime(59.9)).toBe('0:59');
    expect(formatTime(61)).toBe('1:01');
    expect(formatTime(3661)).toBe('1:01:01');
    expect(formatTime(-5)).toBe('0:00');
    expect(formatTime(Infinity)).toBe('0:00');
  });
  it('TestFormatMB_Size', () => {
    expect(formatMB(50 << 20)).toBe('50 MB');
    expect(formatMB(1.5 * (1 << 20))).toBe('1.5 MB');
  });
  it('TestAcceptableVideo_Malformed', () => {
    expect(acceptableVideo({ type: 'video/mp4', name: 'a' })).toBe(true);
    expect(acceptableVideo({ type: '', name: 'clip.WEBM' })).toBe(true);
    expect(acceptableVideo({ type: 'video/quicktime', name: 'clip.mov' })).toBe(false);
    expect(acceptableVideo({ type: 'image/png', name: 'x.png' })).toBe(false);
  });
});

describe('editor integration', () => {
  it('TestConvertSlide_LogicKeepsNumbersAndVideo', () => {
    const n: Slide = { ...newSlide('number', t), min_value: 1, max_value: 9, step: 2, unit: 'kg', correct_value: 5, video: { kind: 'file', src: '/media/v' } };
    const s = convertSlide(n, 'slider', t);
    expect(s).toMatchObject({ type: 'slider', min_value: 1, max_value: 9, step: 2, unit: 'kg', correct_value: 5, video: { kind: 'file', src: '/media/v' } });
    const mc = convertSlide(n, 'multiple_choice', t);
    expect(mc.min_value).toBeUndefined();
  });
  it('TestSampleResults_LogicNewTypes', () => {
    const ic = sampleResults({ ...newSlide('image_choice', t), options: [pic('a'), pic('b', { label: 'B' })] });
    expect(ic.options?.map((o) => o.label)).toEqual(['A a', 'B']);
    expect(ic.options?.[0].image).toBe('/media/a');
    const sl = newSlide('slider', t);
    const plain = sampleResults(sl);
    expect(plain.number?.bins.length).toBe(12);
    expect(plain.number?.correct).toBeUndefined();
    const target = sampleResults({ ...sl, correct_value: 40 });
    expect(target.number).toMatchObject({ correct: 40, tolerance: 5 });
    expect(target.number?.mae).toBeGreaterThan(0);
  });
});
