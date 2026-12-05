// On a phone, tables stack (see docs.css). This names the column of the cells a
// stacked row would otherwise leave unexplained: every cell but the first and
// one whose header reads as a description.
interface Node {
	type: string;
	tagName?: string;
	children?: Node[];
}
interface Context {
	textContent(node: Node): string;
	setProperty(node: Node, key: string, value: string): void;
}

const DESCRIBES = /^(What |Description$|Gives$)/;
const elements = (node: Node): Node[] => (node.children ?? []).filter((c) => c.type === "element");

export const labelCells = {
	name: "label-table-cells",
	element: {
		filter: ["table"],
		visit(table: Node, ctx: Context) {
			const rows = elements(table).flatMap((section) => elements(section).map((row) => ({ head: section.tagName === "thead", row })));
			const headers = rows.filter((r) => r.head).flatMap((r) => elements(r.row).map((th) => ctx.textContent(th)));
			for (const { row } of rows.filter((r) => !r.head)) {
				elements(row).forEach((cell, i) => {
					if (i > 0 && headers[i] && !DESCRIBES.test(headers[i])) ctx.setProperty(cell, "dataLabel", headers[i]);
				});
			}
		},
	},
};
