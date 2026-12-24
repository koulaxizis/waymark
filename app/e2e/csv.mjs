// The programme CSV reader of the Controller pages (11, 0.3b): separators,
// quotes, a header line, times like 9.05, and Greek from Excel (cp1253).
import { parseCSV, decodeCSV } from "../../remote/stage.js";
const t = (x, want) => { const got = JSON.stringify(x); if (got !== JSON.stringify(want)) { console.log("FAIL", got, "want", JSON.stringify(want)); process.exitCode = 1; } };
t(parseCSV('Ώρα;Ομιλητής;Θέμα;Αρχείο;Λεπτά\n9.05;Α;"x; y";a.pdf;15\n\n10:00;Β;;;\n'), { items: [{ time: "09:05", speaker: "Α", title: "x; y", file: "a.pdf", minutes: 15 }, { time: "10:00", speaker: "Β", title: "", file: "", minutes: 0 }] });
t(parseCSV("time,speaker\n09:00,Ann,Intro,a.pptx,20\r\n"), { items: [{ time: "09:00", speaker: "Ann", title: "Intro", file: "a.pptx", minutes: 20 }] });
t(parseCSV("09:00\tΜαρία\tΆνοιγμα\t\t10\n"), { items: [{ time: "09:00", speaker: "Μαρία", title: "Άνοιγμα", file: "", minutes: 10 }] });
t(parseCSV("25:00;x\n"), { error: 1 });
t(parseCSV('09:00;"He said ""hi""";;;5'), { items: [{ time: "09:00", speaker: 'He said "hi"', title: "", file: "", minutes: 5 }] });
// "Μαρία" in cp1253
t(decodeCSV(new Uint8Array([0xCC, 0xE1, 0xF1, 0xDF, 0xE1]).buffer), "Μαρία");
t(decodeCSV(new TextEncoder().encode("Μαρία").buffer), "Μαρία");
console.log("csv done");
