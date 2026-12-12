// Command-line demo for client.mjs.
//
//   export DANADRESSE_API_KEY=dawa_test_...
//   node demo.mjs                                    # runs every demo
//   node demo.mjs autocomplete "Rådhuspladsen 1"
//   node demo.mjs adresse 0a3f50ae-b4ee-32b8-e044-0003ba298018
//   node demo.mjs datavask "Strandvejen 100, 2900 Hellerup"
//   node demo.mjs reverse 12.5683 55.6761
//   node demo.mjs list 2900

import { DanadresseClient, DanadresseError } from "./client.mjs";

const client = DanadresseClient.fromEnv(); // exits with a message if the key is unset

const commands = {
  async autocomplete(q = "Rådhuspladsen 1") {
    for (const s of await client.autocomplete(q, { perSide: 5 })) {
      console.log(`${s.type.padEnd(15)} ${s.forslagstekst.padEnd(50)} id=${s.data?.id}`);
    }
  },
  async adresse(id = "0a3f50ae-b4ee-32b8-e044-0003ba298018") {
    const a = await client.getAdresse(id);
    console.log(a.adressebetegnelse);
    console.log("  adgangsadresse:", a.adgangsadresse.id);
  },
  async datavask(betegnelse = "Strandvejen 100, 2900 Hellerup") {
    const res = await client.datavask(betegnelse);
    console.log("kategori:", res.kategori);
    for (const r of res.resultater.slice(0, 3)) {
      const a = r.aktueladresse ?? r.adresse;
      console.log(`  ${a.vejnavn} ${a.husnr}, ${a.postnr} ${a.postnrnavn}  id=${a.id}  afstand=${r.vaskeresultat.afstand}`);
    }
    if (res.kategori === "B") console.log("  One safe match with small spelling differences: save it with the official text.");
    if (res.kategori === "C") console.log("  Uncertain match: let the user pick a candidate before saving.");
  },
  async reverse(x = "12.5683", y = "55.6761") {
    const a = await client.reverse(Number(x), Number(y));
    console.log(`${a.adressebetegnelse}  id=${a.id}`);
  },
  async list(postnr = "2900", pages = "2") {
    let n = 0;
    for await (const a of client.iterAdresser({ postnr, struktur: "mini" }, { maxPages: Number(pages) })) {
      if (++n <= 5) console.log(" ", a.betegnelse ?? a.id);
    }
    console.log(`${n} addresses read`);
    console.log("rate limit headers:", client.lastRateLimit);
  },
};

const [cmd, ...args] = process.argv.slice(2);

try {
  if (!cmd) {
    for (const name of ["autocomplete", "adresse", "datavask", "reverse"]) {
      console.log(`== ${name}`);
      await commands[name]();
    }
  } else if (commands[cmd]) {
    await commands[cmd](...args);
  } else {
    console.error(`Unknown command "${cmd}". Use one of: ${Object.keys(commands).join(", ")}`);
    process.exit(2);
  }
} catch (err) {
  if (!(err instanceof DanadresseError)) throw err;
  console.error(`API error ${err.status} (${err.code}): ${err.message}`);
  if (err.code === "quota_exceeded" && err.details) {
    const { resets_at, reason, upgrade_url } = err.details;
    console.error(`Refused until ${resets_at} (${reason}). Upgrade or change the budget cap: ${upgrade_url}`);
  }
  process.exit(1);
}
