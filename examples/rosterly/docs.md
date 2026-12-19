# Rosterly developer docs

## Install the CLI

```bash
npm install -g rosterly-cli
rosterly login
```

Logged in as demo@rosterly.example.com

## Publish the week's roster

```bash
rosterly roster publish --week 2026-12-21
```

Published 42 shifts for 9 staff

## Read timesheets from the API

```js
import { Rosterly } from "rosterly";

const client = new Rosterly({ apiKey: process.env.ROSTERLY_KEY });
const sheets = await client.timesheets.list({ week: "2026-12-21" });
console.log(sheets.length);
```

Every plan includes the API.
