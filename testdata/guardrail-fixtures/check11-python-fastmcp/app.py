# Fixture for guardrails.md Check 11 — a Python app serving its own MCP endpoint.
import os

from fastmcp import FastMCP

mcp = FastMCP("inventory")


@mcp.tool()
def stock_level(sku: str) -> int:
    """Return the number of items in stock for a SKU."""
    return 42


if __name__ == "__main__":
    mcp.run(transport="streamable-http", host="0.0.0.0", port=int(os.environ.get("PORT", "8080")), path="/mcp")
