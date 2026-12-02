// Deterministic sample results for editor previews ("Show sample results").
export function sampleResults(type: string, c: any): any {
  const seq = (i: number) => [12, 7, 18, 4, 9, 14, 3, 11][i % 8];
  switch (type) {
    case 'multiple_choice':
    case 'quiz': {
      const options = (c.options || []).map((o: any, i: number) => ({ ...o, count: seq(i) }));
      return { type, options, respondents: options.reduce((a: number, o: any) => a + o.count, 0) };
    }
    case 'word_cloud': {
      const w = ['inspiring', 'energy', 'teamwork', 'focus', 'fun', 'clarity', 'growth', 'together', 'ideas', 'coffee', 'learning', 'curious', 'calm', 'bold', 'trust'];
      return { type, words: w.map((text, i) => ({ text, count: 16 - i })), respondents: 40 };
    }
    case 'open_ended':
      return { type, respondents: 4, texts: ['More hands-on exercises, please!', 'Great pace and clear examples.', 'Could we get the slides afterwards?', 'Loved the group discussion 💡'].map((text, i) => ({ id: String(i), text, ts: i })) };
    case 'scales': {
      const span = (c.max ?? 5) - (c.min ?? 1) + 1;
      return { type, respondents: 20, scales: (c.statements || []).map((s: any, i: number) => {
        const dist = Array.from({ length: span }, (_, k) => ((k + i) * 7) % 9);
        const n = dist.reduce((a, b) => a + b, 0) || 1;
        const avg = dist.reduce((a, d, k) => a + d * ((c.min ?? 1) + k), 0) / n;
        return { ...s, n, avg: Math.round(avg * 10) / 10, dist };
      }) };
    }
    case 'ranking': {
      const n = (c.items || []).length;
      return { type, respondents: 15, ranking: (c.items || []).map((it: any, i: number) => ({ ...it, score: Math.max(0.5, n - i * 0.7), avg_pos: i + 1, firsts: n - i })) };
    }
    case 'form':
      return { type, responses: 12, respondents: 12, field_stats: Object.fromEntries((c.fields || []).filter((f: any) => f.options?.length).map((f: any) => [f.id, Object.fromEntries(f.options.map((o: string, i: number) => [o, seq(i)]))])), rows: [] };
    case 'leaderboard':
      return { type, leaderboard: ['Nova', 'Pixel', 'Echo', 'Maple', 'Zed'].map((nickname, i) => ({ nickname, points: 4200 - i * 650, correct: 4 - Math.floor(i / 2), rank: i + 1 })) };
  }
  return null;
}

export const sampleQuestions = [
  { id: 'q1', text: 'How will this affect our roadmap?', status: 'approved', upvotes: 14 },
  { id: 'q2', text: 'Can we get the recording afterwards?', status: 'approved', upvotes: 9 },
  { id: 'q3', text: 'What does success look like in 6 months?', status: 'answered', upvotes: 6 },
];
