# {{title}}

**Date**: {{date}}

---

## Configuration Files

<!-- lds: Add a table with the columns File, Purpose and Location. Add one
row for each configuration file that the tool reads. -->

**Precedence** (highest to lowest):
1. Command-line flags
2. Environment variables
3. Local configuration file
4. User configuration file
5. Default values

---

## Configuration Schema

### Top-Level Structure

<!-- lds: Add an example in a code block that shows the top-level
structure of the configuration. -->

---

<!-- lds: Add one H2 heading for each configuration section, with the
section name in a code span as its text, for example `server`. For a
nested section, join the names with a dot, for example `server.tls`.
Under each heading, add these parts:
- A description of the section.
- A table with the columns Option, Type, Required, Default and
  Description, and one row for each option.
- An **Example**: line and an example in a code block.
Put a `---` rule between two sections. -->

---

## Type Reference

### Custom Types

<!-- lds: Add one H4 heading for each custom type, with the type name in a
code span as its text. Under each heading, describe the type. Then add
these parts:
- **Valid values**: a list with one item for each value and its meaning.
- **Example**: an example in a code block. -->

---

## Environment Variable Mapping

Configuration values can be set via environment variables:

<!-- lds: Add a table with the columns Config Path and Environment
Variable. Add one row for each configuration value that an environment
variable can set. -->

---

## Validation Rules

<!-- lds: List the rules that the tool uses to validate the
configuration. -->

---

## Complete Example

<!-- lds: Add a complete configuration in a code block, with a note that
tells what it shows. When the example grows past the size threshold, or
you need examples with all options annotated, move it to an appendix
with `lds new appendix`. -->

---

## Appendices

<!-- lds: When a section grows past the size thresholds, move it to an
appendix with `lds new appendix`. For example, move the complete
examples, the formal schema or a migration guide. The command adds the
link to this section. When the page has no appendices, remove this
section. -->

---

## See Also

<!-- lds: Link the related pages, for example the CLI reference and the
architecture overview. -->
