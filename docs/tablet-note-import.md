# Import readable notes on Dot for Tablet

Choose **Home → Open / Import…** or **Open…** in a notebook, then select a
UTF-8 .md, .markdown, .html or .htm file in Android Files. The picker
admits generic, plain text, Markdown and HTML MIME types because different
storage providers label the same file differently. The filename must keep
its extension. Files larger than 1 MiB or over 300 formatted pages are
rejected rather than cut short.

Dot creates a separate notebook in your selected notebook format, numbered
when a name already exists. The source stays untouched. Use the Text tool to
edit a paragraph, heading or code block. Long paragraphs continue on another
A4 page as a new editable block.

Markdown is read as formatted text, not source. Headings, lists, paragraph
breaks, table rows, link labels and preformatted code are kept. Inline
emphasis becomes plain text. Static HTML becomes text, not a browser view:
no styles, scripts, link targets, pictures or remote resources are loaded.
Pages that rely on JavaScript for their content may contain no importable
text. This is not a lossless webpage or Markdown round trip.
