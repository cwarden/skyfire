import { LightningElement, api, track, wire } from "lwc";
import getRecord from "@salesforce/apex/Controller.getRecord";

export default class Example extends LightningElement {
	@api recordId;
	@track items = [];
	@wire(getRecord, { recordId: "$recordId" })
	wiredRecord({ error, data }) {
		if (data) {
			this.items = data.items;
		} else if (error) {
			this.items = [];
		}
	}
	@api
	get value() {
		return this._value;
	}
	set value(v) {
		this._value = v;
	}
	handleClick(event) {
		this.dispatchEvent(new CustomEvent("select", { detail: event.target.value }));
	}
}
