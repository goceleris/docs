import { expect, test } from "bun:test";
import { handWrittenOptionTables, lintPage } from "./docs-style";

const page = (body: string) => `---\ntitle: T\ndescription: One sentence.\n---\n\nYou get a thing.\n\n\`\`\`go file=a.go\n\`\`\`\n\n${body}\n`;
const rules = (body: string) => lintPage(page(body)).map((f) => f.rule.split(":")[0]);

test("a plain page passes", () => {
	expect(lintPage(page("A handler returns an error."))).toEqual([]);
});

// Negative controls: each rule fires.
test.each([
	["emphasis", "This is **important**."],
	["emphasis", "This is *important* to know."],
	["punctuation", "It stops — then returns."],
	["punctuation", "It stops; then it returns."],
	["words", "It simply returns."],
	["words", "It typically returns."],
	["history", "Before v1.6.0 it returned nil."],
	["implementation", "See `celeris/server.go`."],
	["structure", "## Common pitfalls"],
	["code", "```go\nx := 1\n```"],
	["length", "one two three four five six seven eight nine ten one two three four five six seven eight nine ten one two three four five six seven eight nine."],
	["notes", "> A note.\n\ntext\n\n> Another."],
	["tables", "| `Get(key string) error` | Reads. |"],
	["code", "## Heading\n\n```sh\nls\n```"],
])("flags %s: %s", (rule, body) => {
	expect(rules(body)).toContain(rule);
});

test("a name and a call with no parameters pass in a table", () => {
	expect(lintPage(page("| `Get`, `New()` | Reads a value. |"))).toEqual([]);
});

test("a listen address and a program's own file name pass", () => {
	expect(lintPage(page("Save `main.go` and listen on `:8080`."))).toEqual([]);
});

test("a hand-written defaults table fails, a generated one passes", () => {
	const table = "| Field | Default |\n|---|---|\n";
	expect(handWrittenOptionTables(table)).toHaveLength(1);
	expect(handWrittenOptionTables(`<!-- table: x -->\n${table}<!-- end table -->`)).toEqual([]);
});

test("issue numbers only under Known limits when a page asks for that", () => {
	const page = (body: string) => `---\ndescription: A page.\n---\n\n${body}\n`;
	const rules = (body: string) => lintPage(page(body), { issues: "limits" }).map((f) => f.rule);
	expect(rules("## Known limits\n\nIt fails (celeris#12).")).not.toContain("implementation: no source paths or issue numbers");
	expect(rules("## Values\n\nIt fails (celeris#12).")).toContain("implementation: no source paths or issue numbers");
	expect(rules("## Values\n\n> It fails. See celeris#12.")).not.toContain("implementation: no source paths or issue numbers");
});
