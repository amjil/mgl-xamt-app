declare module 'mongolian-editor' {
  export interface EditorBlockNode {
    id?: string | null;
    type: string;
    html: string;
    text?: string;
    data?: Record<string, unknown> | null;
    checked?: boolean;
    collapsed?: boolean;
    number?: string;
    children: EditorBlockNode[];
  }

  export interface EditorCoreOptions {
    mode?: 'richtext' | 'notes';
    history?: boolean;
    trackBlockIds?: boolean;
    showPrintButton?: boolean;
    initialHtml?: string;
    readOnly?: boolean;
    isComposing?: () => boolean;
    onChange?: (nodes: EditorBlockNode[]) => void;
    onRequestLink?: () => string | null;
    onRequestImage?: () => string | null;
    onRequestBookmark?: () => { url: string; title?: string; desc?: string } | null;
  }

  export interface MongolianEditorAPI {
    getHtml(): string;
    setHtml(html: string, opts?: { resetHistory?: boolean }): void;
    getJson(): EditorBlockNode[];
    setJson(nodes: EditorBlockNode[], opts?: { resetHistory?: boolean }): void;
    getBlocks(): EditorBlockNode[];
    setBlocks(nodes: EditorBlockNode[], opts?: { resetHistory?: boolean }): void;
    undo(): boolean;
    redo(): boolean;
    indent(): boolean;
    outdent(): boolean;
    insertBreak(): boolean;
    deleteAtBoundary(): boolean;
    setReadOnly(value: boolean): void;
    focus(): void;
    destroy(): void;
  }

  export function createEditorCore(
    container: string | HTMLElement,
    options?: EditorCoreOptions,
  ): MongolianEditorAPI | null;

  export function createMongolianEditor(
    container: string | HTMLElement,
    options?: EditorCoreOptions,
  ): MongolianEditorAPI | null;
}
