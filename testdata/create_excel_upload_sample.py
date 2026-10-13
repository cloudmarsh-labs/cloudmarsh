import html
import zipfile
from pathlib import Path


OUTPUT = Path(__file__).with_name("excel_upload_sample.xlsx")

SHEETS = [
    (
        "traffic_daily",
        [
            ["id", "business_id", "carrier", "timestmp", "netsentspeed", "netrecvspeed", "active", "remark"],
            ["1", "1001", "移动", "2026-05-18 10:00:00", "123.45", "67.89", "true", "正常行"],
            ["2", "1002", "联通", "2026-05-18 10:05:00", "0", "12.34", "false", "包含零值"],
            ["3", "1003", "电信", "2026-05-18 10:10:00", "88.8", "", "true", "netrecvspeed 为空"],
            ["4", "1004", "移动", "2026-05-18 10:15:00", "101.01", "202.02", "是", "中文布尔"],
        ],
    ),
    (
        "origin_host",
        [
            ["server_id", "hostname", "room_id", "business_id", "recv", "send", "update_at", "src_isp"],
            ["srv-001", "edge-a.example.com", "11", "2001", "102400", "204800", "2026-05-18 11:00:00", "cmcc"],
            ["srv-002", "edge-b.example.com", "12", "2002", "0", "4096", "2026-05-18 11:05:00", "unicom"],
            ["srv-003", "edge-c.example.com", "13", "2003", "", "8192", "2026-05-18 11:10:00", "telecom"],
        ],
    ),
    (
        "edge_cases",
        [
            ["code", "phone_text", "amount", "event_time", "nullable_text", "flag"],
            ["00123", "13800138000", "19.99", "2026/05/18 12:00:00", "", "false"],
            ["A-0007", "021-55667788", "0.01", "2026-05-18", "空值旁边", "true"],
            ["000000", "", "-3.14", "2026-05-18 12:30:00", "中文内容", "否"],
        ],
    ),
]


def escape(value: object) -> str:
    return html.escape(str(value), quote=True)


def column_name(index: int) -> str:
    name = ""
    while index:
        index, remainder = divmod(index - 1, 26)
        name = chr(65 + remainder) + name
    return name


def sheet_xml(rows: list[list[str]]) -> str:
    body = []
    for row_index, row in enumerate(rows, 1):
        cells = []
        for column_index, value in enumerate(row, 1):
            ref = f"{column_name(column_index)}{row_index}"
            cells.append(f'<c r="{ref}" t="inlineStr"><is><t>{escape(value)}</t></is></c>')
        body.append(f'<row r="{row_index}">{"".join(cells)}</row>')
    return (
        '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
        '<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
        f'<sheetData>{"".join(body)}</sheetData>'
        "</worksheet>"
    )


def build_workbook() -> None:
    content_types = [
        '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>',
        '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">',
        '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>',
        '<Default Extension="xml" ContentType="application/xml"/>',
        '<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>',
        '<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>',
    ]
    for index, _ in enumerate(SHEETS, 1):
        content_types.append(
            f'<Override PartName="/xl/worksheets/sheet{index}.xml" '
            'ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>'
        )
    content_types.append("</Types>")

    workbook_sheets = "".join(
        f'<sheet name="{escape(name)}" sheetId="{index}" r:id="rId{index}"/>'
        for index, (name, _) in enumerate(SHEETS, 1)
    )
    workbook = (
        '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
        '<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" '
        'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">'
        f"<sheets>{workbook_sheets}</sheets>"
        "</workbook>"
    )

    root_rels = (
        '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
        '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
        '<Relationship Id="rId1" '
        'Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" '
        'Target="xl/workbook.xml"/>'
        "</Relationships>"
    )

    workbook_rels = [
        '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>',
        '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">',
    ]
    for index, _ in enumerate(SHEETS, 1):
        workbook_rels.append(
            f'<Relationship Id="rId{index}" '
            'Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" '
            f'Target="worksheets/sheet{index}.xml"/>'
        )
    workbook_rels.append(
        f'<Relationship Id="rId{len(SHEETS) + 1}" '
        'Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" '
        'Target="styles.xml"/>'
    )
    workbook_rels.append("</Relationships>")

    styles = (
        '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
        '<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
        '<fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts>'
        '<fills count="1"><fill><patternFill patternType="none"/></fill></fills>'
        '<borders count="1"><border/></borders>'
        '<cellXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/></cellXfs>'
        "</styleSheet>"
    )

    with zipfile.ZipFile(OUTPUT, "w", zipfile.ZIP_DEFLATED) as workbook_zip:
        workbook_zip.writestr("[Content_Types].xml", "".join(content_types))
        workbook_zip.writestr("_rels/.rels", root_rels)
        workbook_zip.writestr("xl/workbook.xml", workbook)
        workbook_zip.writestr("xl/_rels/workbook.xml.rels", "".join(workbook_rels))
        workbook_zip.writestr("xl/styles.xml", styles)
        for index, (_, rows) in enumerate(SHEETS, 1):
            workbook_zip.writestr(f"xl/worksheets/sheet{index}.xml", sheet_xml(rows))


if __name__ == "__main__":
    build_workbook()
    print(OUTPUT)
