# Frequently Asked Questions

## The specification of CSV format

The CSV parser used by csvtk follows the [RFC4180](https://rfc-editor.org/rfc/rfc4180.html) specification.

## Does a CSV round trip preserve CRLF inside quoted fields?

The Go [CSV reader](https://pkg.go.dev/encoding/csv#Reader) converts CRLF
sequences to LF when reading fields, including multiline quoted fields.
For example, selecting every column using `csvtk cut` still parses and
writes the CSV rather than copying the input bytes.

Download this [three-row example CSV](https://spreadsheettoapp.ai/examples/csv-notes-multiline.csv),
which contains a CRLF inside the quoted Notes field on record ML-102.
Then run:

    $ csvtk cut -f 1-4 csv-notes-multiline.csv > out.csv

To check the stored field contents (rather than physical line counts),
compare the parsed values using Python's CSV reader with newline translation
disabled:

```python
import csv

for path in ("csv-notes-multiline.csv", "out.csv"):
    with open(path, newline="", encoding="utf-8") as f:
        rows = list(csv.DictReader(f))
    note = next(row["Notes"] for row in rows if row["Request ID"] == "ML-102")
    print(len(rows), repr(note))
```

With csvtk v0.39.0, both files contain three data records. The original Notes
value contains `\r\n`; the output contains `\n` at the same position.
The quote and comma in the note and all other parsed fields are preserved. Keep the original
file when exact line-ending bytes or field values matter; a successful
parse and matching record count are not a byte-for-byte round-trip guarantee.

## bare " in non-quoted-field

```
   5.  Each field may or may not be enclosed in double quotes (however
       some programs, such as Microsoft Excel, do not use double quotes
       at all).  If fields are not enclosed with double quotes, then
       double quotes may not appear inside the fields.  For example:

       "aaa","bbb","ccc" CRLF
       zzz,yyy,xxx

   6.  Fields containing line breaks (CRLF), double quotes, and commas
       should be enclosed in double-quotes.  For example:

       "aaa","b CRLF
       bb","ccc" CRLF
       zzz,yyy,xxx

   7.  If double-quotes are used to enclose fields, then a double-quote
       appearing inside a field must be escaped by preceding it with
       another double quote.  For example:

       "aaa","b""bb","ccc"
```

If a single double quote appears in an unquoted field, an error will be reported, e.g.,

    $ echo 'a,abc" xyz,d'
    a,abc" xyz,d

    $ echo 'a,abc" xyz,d' | csvtk cut -f 1-
    [ERRO] parse error on line 1, column 6: bare " in non-quoted-field

You can add the flag `-l/--lazy-quotes` to fix this.

    $ echo 'a,abc" xyz,d' | csvtk cut -f 1- -l
    a,"abc"" xyz",d

## extraneous or missing " in quoted-field

For the situation below, `-l/--lazy-quotes` won't help:

    $ echo 'a,"abc" xyz,d'
    a,"abc" xyz,d

    $ echo 'a,"abc" xyz,d' | csvtk cut -f 1-
    [ERRO] parse error on line 1, column 7: extraneous or missing " in quoted-field

    $ echo 'a,"abc" xyz,d' | csvtk cut -f 1- -l
    a,"abc"" xyz,d
    "

    $ echo 'a,"abc" xyz,d' | csvtk cut -f 1- -l | csvtk dim
    file  num_cols  num_rows
    -            2         0

**You need to use [csvtk fix-quotes](https://bioinf.shenwei.me/csvtk/usage/#fix-quotes) (available in v0.29.0 or later)**:

    $ echo 'a,"abc" xyz,d' | csvtk fix-quotes
    a,"""abc"" xyz",d

    $ echo 'a,"abc" xyz,d' | csvtk fix-quotes | csvtk cut -f 1-
    a,"""abc"" xyz",d

    $ echo 'a,"abc" xyz,d' | csvtk fix-quotes | csvtk cut -f 1- | csvtk dim
    file  num_cols  num_rows
    -            3         0

Use [del-quotes](https://bioinf.shenwei.me/csvtk/usage/#del-quotes) if you need the original format after some operations.

    $ echo 'a,"abc" xyz,d' | csvtk fix-quotes | csvtk cut -f 1- | csvtk del-quotes
    a,"abc" xyz,d

## Environment variables

Environment variables for frequently used global flags:

  - `CSVTK_T` for flag `-t/--tabs`
  - `CSVTK_H` for flag `-H/--no-header-row`
  - `CSVTK_QUIET` for flag `--quiet`

You can also create a symbolic link named `tsvtk` to `csvtk`, or simply create a copy
of the executable called `tsvtk`. When invoked as `tsvtk`, `csvtk` will automatically
enable the `-t/--tabs` flag.
