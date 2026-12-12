# Formatted HTML reader for Dot for Tablet

From **Import** or Android Files → **Open with Dot**, choose a UTF-8
`.html`, `.htm`, or `.xhtml` up to 8 MiB. Dot keeps a private, read-only
copy and reopens it from Home or Recents. It does not modify the source
file or turn it into a flattened notebook. Markdown and TXT continue as
editable notebooks.

Self-contained documents retain embedded styles, colors, tables, and static
charts (inline SVG or a data-embedded image). External stylesheets, images,
fonts, iframes, and scripts do not load. For a graph drawn by JavaScript,
export a static SVG or embedded PNG preview before importing. A native
`details`/summary or a same-page heading link can still work.

Android WebView starts only when needed. Closing the reader destroys its
view; going into the background pauses it. JavaScript, file/content access,
storage, remote loads, and navigation out of the document are disabled.
Nothing in the imported document can call an app API.
