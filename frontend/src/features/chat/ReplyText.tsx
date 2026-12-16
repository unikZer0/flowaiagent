import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";

interface ReplyTextProps {
  text: string;
}

export function ReplyText({ text }: ReplyTextProps) {
  return (
    <div className="chat-reply-markdown">
      <Markdown
        remarkPlugins={[remarkGfm]}
        skipHtml
        disallowedElements={["img", "input"]}
        components={{
          a: ({ node: _node, ...props }) => <a {...props} target="_blank" rel="noopener noreferrer" />,
          table: ({ node: _node, ...props }) => (
            <div className="chat-reply-table" tabIndex={0} role="region" aria-label="Results table">
              <table {...props} />
            </div>
          ),
        }}
      >
        {text}
      </Markdown>
    </div>
  );
}
