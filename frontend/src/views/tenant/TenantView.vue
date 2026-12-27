<script setup lang="ts">
import { ChevronRight } from "lucide-vue-next";
import { db as d, addr } from "../../data";
import { filter, match, show } from "../../stores/workspace";
</script>
<template>
  <button
    class="row"
    v-for="p in d.Tenants.filter((t) =>
      match(
        t.Name,
        t.Phone,
        d.Leases.filter((l) => l.People?.includes(t.ID)).map((l) =>
          addr(l.Room),
        ),
      ),
    )"
    @click="show('租客档案', p)"
  >
    <b>{{ p.Name }}</b>{{ p.Phone
    }}<span>{{
      d.Leases.filter((l) => !l.Closed && l.People?.includes(p.ID))
        .map((l) => addr(l.Room))
        .join("、") || "历史租客"
    }}</span
    ><ChevronRight />
  </button>
  <p v-if="!d.Tenants.length">在空房登记入住后，租客档案会出现在这里。</p>
</template>
