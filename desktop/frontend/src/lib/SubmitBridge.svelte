<script lang="ts">
  /**
   * Invisible native submit button.
   *
   * Material Web buttons are form-associated custom elements, but browsers only
   * perform implicit submission (pressing Enter in a text field) when the form
   * owns a native submit button. Rendering this as the form's first child makes
   * Enter work while staying out of the layout, the tab order and the
   * accessibility tree, so the visible Material button remains the only
   * announced submit action.
   */
</script>

<button type="submit" tabindex="-1" aria-hidden="true" class="submit-bridge"></button>

<style>
  .submit-bridge {
    position: absolute;
    width: 1px;
    height: 1px;
    margin: -1px;
    padding: 0;
    border: 0;
    overflow: hidden;
    clip-path: inset(50%);
    pointer-events: none;
  }
</style>
