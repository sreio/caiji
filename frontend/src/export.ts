import { desk, message } from './app';
import { zipSync, strToU8 } from 'fflate';
export async function download(name: string, data: string | Uint8Array) {
  const bytes = typeof data === 'string' ? strToU8(data) : data;
  if (desk()) {
    let raw = '';
    for (let i = 0; i < bytes.length; i += 16384) raw += String.fromCharCode(...bytes.slice(i, i + 16384));
    await desk()!.Save(name, btoa(raw));
  } else {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([new Uint8Array(bytes)]));
    a.download = name;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 30000);
  }
  message('已生成 ' + name);
}
type Cell = string | number;
export function table(name: string, rows: Cell[][], excel: boolean) {
  if (!excel) {
    const csv = rows
      .map((row) =>
        row
          .map((v) => {
            let s = String(v);
            if (typeof v === 'string' && /^\s*[=+@-]/.test(s)) s = "'" + s;
            return '"' + s.replaceAll('"', '""') + '"';
          })
          .join(',')
      )
      .join('\r\n');
    return download(name + '.csv', '\ufeff' + csv);
  }
  const ns = 'http://schemas.openxmlformats.org/';
  const mime = 'application/vnd.openxmlformats-officedocument.spreadsheetml.';
  const link = (target: string, type: string) =>
    strToU8(
      '<Relationships xmlns="' +
        ns +
        'package/2006/relationships"><Relationship Id="rId1" Type="' +
        ns +
        'officeDocument/2006/relationships/' +
        type +
        '" Target="' +
        target +
        '"/></Relationships>'
    );
  const xml = (v: string) =>
    v
      .replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f]/g, '')
      .replaceAll('&', '&amp;')
      .replaceAll('<', '&lt;')
      .replaceAll('>', '&gt;');
  const content = rows
    .map(
      (row) =>
        '<row>' +
        row
          .map((v) =>
            typeof v === 'number'
              ? '<c><v>' + v + '</v></c>'
              : '<c t="inlineStr"><is><t xml:space="preserve">' + xml(v) + '</t></is></c>'
          )
          .join('') +
        '</row>'
    )
    .join('');
  return download(
    name + '.xlsx',
    zipSync({
      '[Content_Types].xml': strToU8(
        '<Types xmlns="' +
          ns +
          'package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Override PartName="/xl/workbook.xml" ContentType="' +
          mime +
          'sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="' +
          mime +
          'worksheet+xml"/></Types>'
      ),
      '_rels/.rels': link('xl/workbook.xml', 'officeDocument'),
      'xl/workbook.xml': strToU8(
        '<workbook xmlns="' +
          ns +
          'spreadsheetml/2006/main" xmlns:r="' +
          ns +
          'officeDocument/2006/relationships"><sheets><sheet name="彩记" sheetId="1" r:id="rId1"/></sheets></workbook>'
      ),
      'xl/_rels/workbook.xml.rels': link('worksheets/sheet1.xml', 'worksheet'),
      'xl/worksheets/sheet1.xml': strToU8(
        '<worksheet xmlns="' +
          ns +
          'spreadsheetml/2006/main"><cols><col min="1" max="24" width="22" customWidth="1"/></cols><sheetData>' +
          content +
          '</sheetData></worksheet>'
      )
    })
  );
}
