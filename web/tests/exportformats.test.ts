import { describe, expect, it } from 'vitest';
import en from '../src/i18n/en.json';
import sv from '../src/i18n/sv.json';
import nb from '../src/i18n/nb.json';
import da from '../src/i18n/da.json';
import fi from '../src/i18n/fi.json';
import { contentFormats, extraFormats, formatLabel, isImageFormat, withFormat } from '../src/lib/exportformats';
import { analyticsExportURL } from '../src/lib/analytics';
import { breakdownExportURL, insightsExportURL, reportFormatsAll } from '../src/lib/breakdown';
import { exportURL, moreReportFormats } from '../src/lib/wordgroups';

describe('export formats', () => {
  it('lists the document and picture formats', () => {
    expect([...extraFormats]).toEqual(['pdf', 'docx', 'rtf', 'svg', 'jpg']);
    expect([...contentFormats]).toEqual(['pdf', 'pptx', 'docx', 'rtf', 'svg', 'jpg']);
    expect(moreReportFormats).toEqual(['docx', 'rtf', 'svg', 'jpg']);
    for (const f of ['docx', 'rtf', 'svg', 'jpg']) expect(reportFormatsAll).toContain(f);
    expect(isImageFormat('svg') && isImageFormat('jpg')).toBe(true);
    expect(isImageFormat('pdf')).toBe(false);
  });

  it('has a label for every format in every language', () => {
    for (const cat of [en, sv, nb, da, fi] as Record<string, string>[]) {
      for (const f of [...contentFormats]) expect(cat[formatLabel(f)], f).toBeTruthy();
      for (const f of reportFormatsAll) expect(cat['report.format.' + f], f).toBeTruthy();
      expect(cat['export.more']).toBeTruthy();
      expect(cat['export.imagesHint']).toBeTruthy();
    }
    // Real translations, not English copies.
    expect((sv as Record<string, string>)['export.more']).not.toBe((en as Record<string, string>)['export.more']);
    expect((fi as Record<string, string>)['export.fmt.svg']).not.toBe((en as Record<string, string>)['export.fmt.svg']);
  });

  it('builds export URLs', () => {
    expect(withFormat('/api/v1/presentations/p1/document', 'docx')).toBe('/api/v1/presentations/p1/document?format=docx');
    expect(withFormat('/x?format=yaml&a=1', 'jpg')).toBe('/x?format=jpg&a=1');
    expect(exportURL('p 1', 'rtf')).toBe('/api/v1/presentations/p%201/results/export/rtf');
    expect(analyticsExportURL('p1', 'svg', 'session:a', 'session:b')).toContain('/analytics/export/svg?');
    expect(insightsExportURL('p1', 'jpg')).toContain('/insights/export/jpg');
    expect(breakdownExportURL('p1', 'pdf', { source: 's', target: 't' })).toContain('/breakdown/export/pdf?');
  });
});
